"""Stream only approved evidence from the single live Go acceptance test."""
import json
import os
import re
import subprocess
import sys

test = "TestAccMonitoringGroupResource"
command = ["go", "test", "-json", "-count=1", "-timeout", "12m",
           "-run", f"^{test}$", "./internal/provider"]
passed = False
names = False
env = dict(os.environ, TF_ACC="1")
with subprocess.Popen(command, env=env, stdout=subprocess.PIPE, text=True) as run:
    for line in run.stdout:
        event = json.loads(line)
        if event.get("Test") != test:
            continue
        if event["Action"] == "pass":
            passed = True
        text = event.get("Output", "").strip()
        match = re.search(r"Disposable groups: (tf-acc-group-\d+) (tf-acc-group-\d+)$", text)
        if match:
            print("Monitoring group names", *match.groups(), flush=True)
            names = True
if run.returncode or not passed or not names:
    sys.exit("Live verification incomplete. Inspect the named groups before retrying.")
print("Monitoring lifecycle, import and cleanup verified.")
