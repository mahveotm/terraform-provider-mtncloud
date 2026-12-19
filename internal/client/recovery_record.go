package client

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Verify the original compact signing input using only the runner's pinned key.
// Neither the protected header nor the record can select the verification key.
func verifyRecoveryRecord(file, publicKey, expectedType string, out any) (string, error) {
	const limit = 64 << 10
	unreadable := errors.New("expected a readable regular recovery record file of at most 64 KiB")
	invalid := errors.New("invalid recovery record signature, protected header or public key")
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", unreadable
	}
	f, err := os.Open(file)
	if err != nil {
		return "", unreadable
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", unreadable
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return "", unreadable
	}

	compact := bytes.TrimSpace(raw)
	parts := strings.SplitN(string(compact), ".", 3)
	if len(parts) != 3 || len(publicKey) != base64.RawURLEncoding.EncodedLen(ed25519.PublicKeySize) {
		return "", invalid
	}
	key, ok := recoveryBase64(publicKey)
	sig, valid := recoveryBase64(parts[2])
	if !ok || len(key) != ed25519.PublicKeySize || !valid || !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), sig) {
		return "", invalid
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if !recoveryObject(parts[0], &header) || header.Alg != "Ed25519" || expectedType == "" || header.Typ != expectedType {
		return "", invalid
	}
	if !recoveryObject(parts[1], out) {
		return "", errors.New("invalid recovery record claims")
	}
	return fmt.Sprintf("%x", sha256.Sum256(compact)), nil
}

// A round trip also rejects embedded line breaks and noncanonical tail bits.
func recoveryBase64(part string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(part)
	return raw, err == nil && base64.RawURLEncoding.EncodeToString(raw) == part
}

var recoveryKey = regexp.MustCompile(`^[a-z_0-9]+$`)

func recoveryObject(part string, out any) bool {
	raw, ok := recoveryBase64(part)
	if !ok || !utf8.Valid(raw) || uniquePolicyKeys(json.NewDecoder(bytes.NewReader(raw))) != nil {
		return false
	}
	// Both v1 objects are flat. Exclude Unicode aliases that encoding/json
	// can case-fold onto the same struct field under two different keys.
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return false
	}
	for key := range fields {
		if !recoveryKey.MatchString(key) {
			return false
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil
}
