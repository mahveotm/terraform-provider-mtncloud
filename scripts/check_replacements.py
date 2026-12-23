"""Reject destroy-first replacements in a saved Terraform plan before apply."""
import argparse
import json
from pathlib import Path
import subprocess
import sys

PROVIDER = "registry.terraform.io/mahveotm/mtncloud"


def unsafe_replacements(plan):
    if (not isinstance(plan, dict) or not plan["format_version"].startswith("1.")
            or not isinstance(plan["planned_values"], dict)
            or not isinstance(plan["resource_changes"], list)
            or plan.get("errored", False) is not False
            or plan.get("complete", True) is not True):
        raise ValueError

    blocked = set()
    for entry in plan["resource_changes"]:
        if entry["mode"] != "managed" or entry["provider_name"] != PROVIDER:
            continue
        actions = entry["change"]["actions"]
        if actions == ["delete", "create"]:
            blocked.add(entry["type"])
        elif actions not in (["create", "delete"], ["no-op"], ["read"], ["create"],
                             ["update"], ["delete"], ["forget"], ["create", "forget"]):
            raise ValueError
    return blocked


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("plan", type=Path, help="saved binary plan from terraform plan -out")
    args = parser.parse_args()
    try:
        # Never print Terraform output or instance addresses. Both may contain secrets.
        raw = subprocess.check_output(
            ["terraform", "show", "-json", str(args.plan.resolve(strict=True))],
            stderr=subprocess.DEVNULL,
        )
        blocked = unsafe_replacements(json.loads(raw))
    except (OSError, subprocess.CalledProcessError, ValueError, KeyError, TypeError, AttributeError):
        print("Cannot verify a complete Terraform plan. Check the plan and provider installation.", file=sys.stderr)
        return 2
    if blocked:
        print("Destroy-first replacement blocked for " + ", ".join(sorted(blocked)), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
