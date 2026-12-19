"""Run only named live checks and expose allowlisted JSON Lines evidence."""
import argparse
import json
import os
import re
import signal
import subprocess
import sys
import uuid

TESTS = {
    "compute": "TestAccComputePlacement",
    "monitoring": "TestAccMonitoringGroupResource",
    "security": "TestAccCredentialResource",
    "automation": "TestAccExecuteScheduleResource",
    "networking": "TestAccIsolatedSecurityGroup",
}
REQUIRED = {
    "compute": ("MTN_ACCEPTANCE_INSTANCE_ID", "MTN_ACCEPTANCE_NETWORK_ID"),
    "networking": ("MTN_CLOUD_GROUP", "MTN_CLOUD_RESOURCE_POOL"),
}
RUN_ID = uuid.uuid4().hex
interrupted = False


def report(suite, **fields):
    print(json.dumps(dict(run_id=RUN_ID, suite=suite, **fields)), flush=True)


def stop(_signal, _frame):
    # Let the active Terraform test finish its normal destroy and verification.
    global interrupted
    interrupted = True


def check(suite):
    if suite == "monitoring":
        # Share the GET-only contract check with the standalone Make target.
        catalog = subprocess.run(["make", "catalog-check"], stdout=subprocess.DEVNULL,
                                 stderr=subprocess.DEVNULL)
        if catalog.returncode:
            report(suite, reason="catalog check failed")
            return "failed"
        if interrupted:
            return "skipped"
    test = TESTS[suite]
    env = dict(os.environ, TF_ACC="1",
               MTN_ACCEPTANCE_NETWORKING="1" if suite == "networking" else "0")
    command = ["go", "test", "-json", "-count=1", "-timeout", "12m",
               "-run", f"^{test}$", "./internal/provider"]
    names, created, absent = [], [], []
    result = "fail"
    with subprocess.Popen(command, env=env, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, start_new_session=True) as run:
        for line in run.stdout:
            try:
                event = json.loads(line)
            except (ValueError, UnicodeError):
                continue
            if event.get("Test") != test:
                continue
            if event["Action"] in ("pass", "fail", "skip"):
                result = event["Action"]
            text = event.get("Output", "").strip()
            match = re.search(r"Disposable names: ((?:tf-acc-[a-z]+-[0-9]+ ?){1,2})$", text)
            if match:
                names = match[1].split()
                report(suite, names=names)
            match = re.search(r"Acceptance (ID|absent): ([0-9]+)$", text)
            if match:
                target = created if match[1] == "ID" else absent
                target.append(int(match[2]))
                report(suite, **{match[1].lower(): target[-1]})
    if run.returncode or result == "fail":
        return "failed"
    if result == "skip":
        return "skipped"
    if suite != "compute" and (not names or len(created) != 1 or created != absent):
        return "failed"
    return "passed"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("suite", nargs="?", default="monitoring", choices=[*TESTS, "full"])
    selected = parser.parse_args().suite
    suites = list(TESTS) if selected == "full" else [selected]
    signal.signal(signal.SIGINT, stop)
    signal.signal(signal.SIGTERM, stop)
    blocked = {}
    for suite in suites:
        missing = [key for key in REQUIRED.get(suite, ()) if not os.getenv(key, "").strip()]
        if suite == "compute" and len(missing) == 2:
            missing = []
        if not (os.getenv("MTN_CLOUD_TOKEN_FILE") or os.getenv("MTN_CLOUD_TOKEN")):
            missing.append("MTN_CLOUD_TOKEN_FILE or MTN_CLOUD_TOKEN")
        if suite not in ("monitoring", "compute") and os.getenv("MTN_ACCEPTANCE_WRITES") != "yes":
            missing.append("MTN_ACCEPTANCE_WRITES=yes")
        if missing:
            blocked[suite] = missing
    if blocked:
        for suite in suites:
            if suite in blocked:
                report(suite, status="blocked", required=blocked[suite])
            else:
                report(suite, status="skipped")
        return 1

    failures = False
    for suite in suites:
        if failures or interrupted:
            report(suite, status="skipped")
            continue
        if suite == "compute":
            report(suite, scope="placement" if os.getenv("MTN_ACCEPTANCE_INSTANCE_ID") else "inventory")
        report(suite, status="started")
        status = check(suite)
        report(suite, status=status)
        failures = status != "passed"
    if interrupted:
        report(selected, status="interrupted")
        return 130
    return int(failures)


if __name__ == "__main__":
    sys.exit(main())
