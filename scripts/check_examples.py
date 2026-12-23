"""Validate the example modules and Registry snippets with the Makefile override."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile


# Each tuple forms one root module. Keep related snippets together so Terraform
# checks their references against the actual resources shown in the docs.
SHARED = [
    ("power_schedule", "instance_power_schedule"),
    ("execute_schedule", "task", "workflow", "job"),
    ("load_balancer", "load_balancer_pool", "load_balancer_member",
     "load_balancer_listener", "load_balancer_health_monitor", "load_balancer_floating_ip"),
    ("mos_bucket", "mos_object"),
    ("user", "user_group"),
    ("volume", "volume_attachment"),
]


def validate(directory):
    result = subprocess.run(["terraform", "validate", "-no-color"], cwd=directory,
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    if result.returncode:
        sys.exit(result.stdout)


def check_reference():
    # A CLI that predates actions, for example, can silently omit their pages.
    output = subprocess.check_output(["terraform", "providers", "schema", "-json"],
                                     cwd="examples/provider")
    provider = json.loads(output)["provider_schemas"]["registry.terraform.io/mahveotm/mtncloud"]
    for kind in ("resource", "data_source", "ephemeral_resource", "action"):
        directory = Path("docs") / (kind.replace("_", "-") + "s")
        types = set(provider.get(kind + "_schemas", {}))
        pages = {"mtncloud_" + p.stem for p in directory.glob("*.md")}
        if types != pages:
            sys.exit(f"{directory}: schema and pages disagree for {sorted(types ^ pages)}")


def main():
    check_reference()
    examples = Path("examples")
    modules = {p.parent for p in examples.glob("*/*.tf")}
    modules.update(p.parent for p in Path("skills").glob("*/assets/*/*.tf"))
    snippets = {p.parent for p in examples.glob("*/*/*.tf")}
    for directory in sorted(modules):
        print("Validating", directory, flush=True)
        validate(directory)

    provider = (examples / "provider/provider.tf").read_text().split('data "')[0]
    groups = []
    for names in SHARED:
        group = [examples / "resources" / ("mtncloud_" + name) for name in names]
        for directory in group:
            snippets.remove(directory)
        groups.append(group)
    groups.extend([directory] for directory in sorted(snippets))
    for group in groups:
        print("Validating", *group, flush=True)
        with tempfile.TemporaryDirectory() as tmp:
            files = [p for directory in group for p in sorted(directory.glob("*.tf"))]
            for source in files:
                (Path(tmp) / f"{source.parent.name}-{source.name}").write_bytes(source.read_bytes())
            if not any("required_providers" in source.read_text() for source in files):
                (Path(tmp) / "provider.tf").write_text(provider)
            validate(tmp)


if __name__ == "__main__":
    main()
