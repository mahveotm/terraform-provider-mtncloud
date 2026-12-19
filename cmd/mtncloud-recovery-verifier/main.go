// Command mtncloud-recovery-verifier runs separately from Terraform on a
// trusted Unix runner. Guest access is delegated to an approved local adapter.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"

	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || (args[0] != "capture" && args[0] != "restore" && args[0] != "public-key") {
		fmt.Fprintln(os.Stderr, "Usage: mtncloud-recovery-verifier public-key|capture|restore -h")
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			return flag.ErrHelp
		}
		return errors.New("expected a verifier operation")
	}
	op := args[0]
	flags := flag.NewFlagSet(op, flag.ContinueOnError)
	keyPath := flags.String("key", "", "owner-only Ed25519 PKCS#8 PEM file")
	var d client.RecoveryDrill
	var token, adapter string
	var principal int64
	if op != "public-key" {
		flags.StringVar(&token, "token-file", "", "MTN API token file on the runner")
		flags.Int64Var(&principal, "principal", 0, "optional permitted MTN user ID")
		flags.Int64Var(&d.TenantID, "tenant", 0, "expected MTN tenant ID")
		flags.Int64Var(&d.ProjectID, "project", 0, "expected MTN project ID")
		flags.Int64Var(&d.InstanceID, "instance", 0, "VM ID for this operation")
		flags.Int64Var(&d.NetworkID, "network", 0, "dedicated private network ID for this VM")
		flags.Int64Var(&d.BackupID, "backup", 0, "external backup series ID")
		flags.StringVar(&d.ReviewID, "review", "", "fresh CI challenge shared by both steps")
		flags.StringVar(&d.CaptureDir, "capture", "", "absolute directory for the archive and signed capture")
		flags.StringVar(&adapter, "adapter", "", "absolute path to the trusted guest adapter")
		if op == "restore" {
			flags.StringVar(&d.OutputDir, "out", "", "new absolute directory for backup.jws and drill.jws")
		}
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	key, err := readKey(*keyPath)
	if err != nil {
		return err
	}
	if op == "public-key" {
		fmt.Println(base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
		return nil
	}
	if !filepath.IsAbs(adapter) {
		return errors.New("an absolute adapter path is required")
	}
	if token == "" || d.TenantID <= 0 || principal < 0 {
		return errors.New("supply -token-file and a positive -tenant and check -principal")
	}
	cfg := client.Config{TokenFile: token, ExpectedTenantID: d.TenantID}
	if principal > 0 {
		cfg.AllowedPrincipalIDs = []int64{principal}
	}
	c, err := client.New(cfg)
	if err != nil {
		return err
	}
	d.Key = key
	d.Adapter = guestAdapter(adapter).invoke
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	return c.RunRecoveryDrill(ctx, op, d)
}

func readKey(path string) (ed25519.PrivateKey, error) {
	invalid := errors.New("expected a private, regular Ed25519 PKCS#8 PEM file (mode 0600 or 0400)")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || (info.Mode().Perm() != 0600 && info.Mode().Perm() != 0400) || info.Size() > 4096 {
		return nil, invalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, invalid
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, invalid
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(ed25519.PrivateKey)
	if err != nil || !ok {
		return nil, invalid
	}
	return key, nil
}

type guestAdapter string

// Do not inherit the runner's credentials, or relay raw guest output on error.
func (a guestAdapter) invoke(ctx context.Context, op string, instance int64, nonce, archive string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, string(a), op, strconv.FormatInt(instance, 10), nonce, archive)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	cmd.WaitDelay = 5 * time.Second
	var output adapterOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return nil, errors.New("guest operation failed or output exceeded 4 KiB")
	}
	return output.data.Bytes(), nil
}

// Use Cmd.WaitDelay to bound pipe draining even if an adapter leaves a child running.
type adapterOutput struct{ data bytes.Buffer }

func (out *adapterOutput) Write(p []byte) (int, error) {
	if out.data.Len()+len(p) > 4096 {
		return 0, errors.New("oversized adapter response")
	}
	return out.data.Write(p)
}
