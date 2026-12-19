package provider

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

// make compatibility builds both binaries. Use one local state and change
// only the provider binary between apply and plan.
func TestProviderCompatibility(t *testing.T) {
	builds := os.Getenv("COMPAT_DIR")
	if builds == "" {
		t.Skip("run make compatibility to build the release and checkout")
	}
	dir := t.TempDir()
	config, _ := instanceFixture(t, "running")
	const source = "registry.terraform.io/mahveotm/mtncloud"
	hcl := `terraform {
  required_providers {
    mtncloud = { source = "mahveotm/mtncloud" }
  }
}
` + config("dev", "one", "web", `floating_ip_pool = "public"`)
	const registration = `
resource "mtncloud_storage_bucket" "existing" {
 name = "existing"
 bucket_name = "archive"
 endpoint = "https://storage.example.invalid"
 create_bucket = false
 access_key = "fixture-access"
 secret_key = "fixture-secret"
}
`
	writeConfig := func(t *testing.T, config string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeConfig(t, hcl+registration)
	for _, build := range []string{"baseline", "current"} {
		rc := fmt.Sprintf("provider_installation {\n  dev_overrides {\n    %q = %q\n  }\n}\n", source, filepath.Join(builds, build))
		if err := os.WriteFile(filepath.Join(dir, build+".tfrc"), []byte(rc), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(t *testing.T, build string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "terraform", args...)
		cmd.Dir = dir
		// Do not inherit credentials, CLI arguments, backends or plugin overrides.
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + dir,
			"CHECKPOINT_DISABLE=1",
			"TF_CLI_CONFIG_FILE=" + filepath.Join(dir, build+".tfrc"),
		}
		out, err := cmd.Output()
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				t.Log(string(exit.Stderr))
			}
			t.Fatalf("%s terraform %v: %v\n%s", build, args, err, out)
		}
		return out
	}
	t.Run("schema", func(t *testing.T) {
		read := func(build string) *tfjson.ProviderSchema {
			var schemas tfjson.ProviderSchemas
			if err := json.Unmarshal(run(t, build, "providers", "schema", "-json"), &schemas); err != nil {
				t.Fatal(err)
			}
			s := schemas.Schemas[source]
			if s == nil || s.ConfigSchema == nil || len(s.ResourceSchemas) == 0 || len(s.DataSourceSchemas) == 0 {
				t.Fatalf("%s: missing provider, resource or data source schemas", build)
			}
			t.Logf("%s: %d resources, %d data sources", build, len(s.ResourceSchemas), len(s.DataSourceSchemas))
			return s
		}
		old, next := read("baseline"), read("current")
		checkSchema(t, "provider", old.ConfigSchema, next.ConfigSchema)
		for name, schema := range old.EphemeralResourceSchemas {
			checkSchema(t, "ephemeral."+name, schema, next.EphemeralResourceSchemas[name])
		}
		for name, schema := range old.ActionSchemas {
			current := next.ActionSchemas[name]
			if current == nil {
				t.Errorf("action.%s removed", name)
				continue
			}
			if schema.Block != nil {
				checkBlock(t, "action."+name, schema.Block, current.Block)
			}
		}
		for name, schema := range old.ResourceSchemas {
			checkSchema(t, "resource."+name, schema, next.ResourceSchemas[name])
		}
		for name, schema := range old.DataSourceSchemas {
			checkSchema(t, "data."+name, schema, next.DataSourceSchemas[name])
		}
	})
	t.Run("upgrade", func(t *testing.T) {
		run(t, "baseline", "apply", "-auto-approve", "-input=false", "-no-color")
		state := strings.TrimSpace(string(run(t, "baseline", "state", "list")))
		if state != "mtncloud_instance.app\nmtncloud_network.net\nmtncloud_storage_bucket.existing" {
			t.Fatalf("unexpected release state: %v", state)
		}
		// Exit 2 (any planned change) must fail just like a state decoding error.
		run(t, "current", "plan", "-detailed-exitcode", "-input=false", "-no-color")
		// Switch the same registration to versioned inputs. Only synthetic values
		// are used here, and a replacement is rejected by the HTTP fixture.
		migrated := strings.Replace(registration, `access_key = "fixture-access"
 secret_key = "fixture-secret"`, `access_key_wo = "rotation-access"
 access_key_wo_version = 1
 secret_key_wo = "rotation-secret"
 secret_key_wo_version = 1`, 1)
		writeConfig(t, hcl+migrated)
		run(t, "current", "apply", "-auto-approve", "-input=false", "-no-color")
		saved := string(run(t, "current", "state", "pull"))
		for _, value := range []string{"fixture-access", "fixture-secret", "rotation-access", "rotation-secret"} {
			if strings.Contains(saved, value) {
				t.Fatal("storage credential retained after migration")
			}
		}
		run(t, "current", "plan", "-detailed-exitcode", "-input=false", "-no-color")
	})
}

func checkSchema(t *testing.T, path string, old, next *tfjson.Schema) {
	if next == nil {
		t.Errorf("%s removed", path)
		return
	}
	if old.Version > next.Version {
		t.Errorf("%s schema version decreased from %d to %d", path, old.Version, next.Version)
	}
	checkBlock(t, path, old.Block, next.Block)
}

func checkBlock(t *testing.T, path string, old, next *tfjson.SchemaBlock) {
	if next == nil {
		t.Errorf("%s block removed", path)
		return
	}
	checkAttributes(t, path, old.Attributes, next.Attributes)
	for name, before := range old.NestedBlocks {
		field := path + "." + name
		after := next.NestedBlocks[name]
		if after == nil {
			t.Errorf("%s block removed", field)
			continue
		}
		checkNesting(t, field, before.NestingMode, after.NestingMode, before.MinItems, after.MinItems, before.MaxItems, after.MaxItems)
		checkBlock(t, field, before.Block, after.Block)
	}
	for name, after := range next.NestedBlocks {
		if old.NestedBlocks[name] == nil && after.MinItems > 0 {
			t.Errorf("%s.%s added required block", path, name)
		}
	}
}

// Terraform represents an unbounded maximum with zero.
func checkNesting(t *testing.T, path string, oldMode, mode tfjson.SchemaNestingMode, oldMin, minItems, oldMax, maxItems uint64) {
	if oldMode != mode || minItems > oldMin || (maxItems > 0 && (oldMax == 0 || maxItems < oldMax)) {
		t.Errorf("%s incompatible nesting or item limits: %s [%d,%d] -> %s [%d,%d]", path, oldMode, oldMin, oldMax, mode, minItems, maxItems)
	}
}

func checkAttributes(t *testing.T, path string, old, next map[string]*tfjson.SchemaAttribute) {
	for name, before := range old {
		field := path + "." + name
		after := next[name]
		if after == nil {
			t.Errorf("%s attribute removed", field)
			continue
		}
		if !before.AttributeType.Equals(after.AttributeType) || (before.AttributeNestedType == nil) != (after.AttributeNestedType == nil) {
			t.Errorf("%s type changed", field)
		}
		if (before.Optional || before.Required) && !after.Optional && !after.Required {
			t.Errorf("%s no longer accepts configuration", field)
		}
		if before.Sensitive && !after.Sensitive {
			t.Errorf("%s lost sensitive marking", field)
		}
		if before.WriteOnly != after.WriteOnly {
			t.Errorf("%s write-only behavior changed", field)
		}
		if a, b := before.AttributeNestedType, after.AttributeNestedType; a != nil && b != nil {
			checkNesting(t, field, a.NestingMode, b.NestingMode, a.MinItems, b.MinItems, a.MaxItems, b.MaxItems)
			checkAttributes(t, field, a.Attributes, b.Attributes)
		}
	}
	for name, after := range next {
		if after.Required && (old[name] == nil || !old[name].Required) {
			t.Errorf("%s.%s newly required", path, name)
		}
	}
}
