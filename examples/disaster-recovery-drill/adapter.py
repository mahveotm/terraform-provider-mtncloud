#!/usr/bin/env python3
"""Run adapter.py capture|restore INSTANCE_ID NONCE ABSOLUTE_ARCHIVE_PATH.

Use a trusted runner with private connectivity to two disposable Linux guests.
Create ~/.config/mtncloud-drill/hosts.json (mode 0600) mapping the verified MTN
instance IDs to distinct SSH aliases, e.g. {"201":"drill-src","305":"drill-dst"}.
Configure each alias in ~/.ssh/config with its private address and IdentityFile.
Pin both host keys independently in known_hosts. The runner passes only PATH,
so use a dedicated noninteractive identity that needs no SSH agent.

Each guest needs SSH as postgres, local PostgreSQL peer authentication and
Python 3.9+ with PostgreSQL tools in /usr/bin. Restore only this trusted
runner's own captures. Each operation creates a new database, left on the
disposable guest until teardown. Reusing a database name fails.
"""

import hashlib
import json
import os
import re
import shlex
import stat
import subprocess
import sys
from datetime import datetime
from pathlib import Path


def private_bytes(path):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as source:
        info = os.fstat(fd)
        if (not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid()
                or info.st_mode & 0o077):
            raise ValueError("expected a private runner file")
        return source.read()


def run(operation, instance_id, nonce, archive):
    if (operation not in ("capture", "restore")
            or not re.fullmatch(r"[1-9][0-9]{0,18}", instance_id)
            or int(instance_id) > 2**63 - 1
            or not re.fullmatch(r"[0-9a-f]{32}", nonce)
            or not Path(archive).is_absolute()):
        raise ValueError("invalid drill arguments")

    hosts = json.loads(private_bytes(Path.home() / ".config/mtncloud-drill/hosts.json"))
    host = hosts[instance_id]
    if (not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]*", host)
            or list(hosts.values()).count(host) != 1):
        raise ValueError("invalid or shared SSH alias")
    database = f"mtn_drill_{operation}_{nonce}"
    ledger = Path(__file__).with_name("ledger.py").read_bytes()

    def guest(*args, data=b""):
        command = shlex.join(["env", "-i", "PATH=/usr/bin:/bin", "PGUSER=postgres",
                              f"PGDATABASE={database}", *args])
        return subprocess.run(
            ["ssh", "-T", "-l", "postgres", "-o", "BatchMode=yes",
             "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
             "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes",
             "-o", "ControlPath=none", "-o", "ConnectTimeout=10",
             "--", host, command],
            input=data, capture_output=True, check=True, timeout=60,
        ).stdout

    def create_database():
        guest("createdb", "-w", "--maintenance-db=postgres", "--template=template0", database)

    def summary():
        row = json.loads(guest("python3", "-I", "-", "read", data=ledger))
        if (not re.fullmatch(r"[0-9a-f]{64}", row["sha256"])
                or type(row["transactions"]) is not int or row["transactions"] != 4):
            raise ValueError("invalid ledger summary")
        datetime.strptime(row["recovered_through"], "%Y-%m-%dT%H:%M:%S.%fZ")
        return {key: row[key] for key in ("sha256", "transactions", "recovered_through")}

    if operation == "capture":
        fd = os.open(archive, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "wb") as destination:
            create_database()
            guest("python3", "-I", "-", "seed", data=ledger)
            result = summary()
            dump = guest("pg_dump", "-w", "-Fc", "--no-privileges",
                         "--table=public.drill_postings", database)
            if not dump.startswith(b"PGDMP"):
                raise ValueError("invalid PostgreSQL archive")
            destination.write(dump)
            destination.flush()
            os.fsync(fd)
    else:
        dump = private_bytes(archive)
        if not dump.startswith(b"PGDMP"):
            raise ValueError("invalid PostgreSQL archive")
        create_database()
        guest("pg_restore", "-w", "-Fc", "--exit-on-error", "--single-transaction",
              "--no-owner", "--no-privileges", "--dbname", database, data=dump)
        result = summary()

    result.update(archive_sha256=hashlib.sha256(dump).hexdigest(),
                  nonce=nonce, instance_id=int(instance_id))
    print(json.dumps(result, separators=(",", ":")))


if __name__ == "__main__":
    if len(sys.argv) != 5:
        raise SystemExit("Usage: adapter.py capture|restore INSTANCE_ID NONCE ABSOLUTE_ARCHIVE_PATH")
    try:
        run(*sys.argv[1:])
    except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError):
        raise SystemExit("PostgreSQL drill adapter failed") from None
