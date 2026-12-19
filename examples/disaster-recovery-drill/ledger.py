"""Synthetic payments ledger for a disposable PostgreSQL recovery drill."""

import hashlib
import json
import subprocess
import sys
from collections import defaultdict
from contextlib import closing
from http.client import HTTPConnection, HTTPException
from http.server import BaseHTTPRequestHandler, HTTPServer
from threading import Thread


SEED = """
BEGIN;
CREATE TABLE public.drill_postings (
    transaction_id integer NOT NULL,
    booked_at timestamptz NOT NULL,
    account text NOT NULL,
    kobo bigint NOT NULL CHECK (kobo <> 0),
    PRIMARY KEY (transaction_id, account)
);
WITH transfers (id, payer, payee, amount) AS (
    VALUES (1, 'funding',  'wallet',   100000),
           (2, 'wallet',   'merchant',  30000),
           (3, 'merchant', 'wallet',     5000),
           (4, 'merchant', 'fees',       1500)
)
INSERT INTO public.drill_postings
SELECT id, statement_timestamp() - (4 - id) * interval '1 second', account, kobo
FROM transfers
CROSS JOIN LATERAL (VALUES (payer, -amount), (payee, amount)) AS postings(account, kobo);
COMMIT;
"""

TRANSACTIONS = """
SELECT json_build_array(
    transaction_id,
    to_char(booked_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
    json_agg(json_build_array(account, kobo) ORDER BY account COLLATE "C")
)
FROM public.drill_postings
GROUP BY transaction_id, booked_at
ORDER BY transaction_id, booked_at;
"""


def query(sql):
    # libpq reads the connection settings from the caller's PG environment.
    result = subprocess.run(
        ["psql", "-X", "-w", "-qAt", "-v", "ON_ERROR_STOP=1"],
        input=sql, text=True, capture_output=True, check=True, timeout=20,
    )
    return result.stdout


def compact(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":")).encode("utf-8")


def ledger_summary():
    rows = [json.loads(line) for line in query(TRANSACTIONS).splitlines()]
    if len(rows) != 4:
        raise ValueError("unexpected transaction count")
    balances = defaultdict(int)
    latest = ""
    for expected, (number, timestamp, entries) in enumerate(rows, 1):
        if number != expected or timestamp <= latest:
            raise ValueError("invalid transaction sequence")
        if len(entries) != 2 or sum(amount for _, amount in entries) != 0:
            raise ValueError("unbalanced transaction")
        for account, amount in entries:
            balances[account] += amount
        latest = timestamp
    if balances != {"funding": -100000, "wallet": 75000, "merchant": 23500, "fees": 1500}:
        raise ValueError("unexpected account balances")
    return {
        "sha256": hashlib.sha256(compact(rows)).hexdigest(),
        "recovered_through": latest,
        "transactions": len(rows),
    }


class LedgerHandler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path != "/ledger/summary":
            self.send_error(404)
            return
        try:
            body = compact(ledger_summary())
        except (ValueError, TypeError, OSError, subprocess.SubprocessError):
            self.send_error(503, "Ledger unavailable or inconsistent")
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def read():
    with HTTPServer(("127.0.0.1", 0), LedgerHandler) as server:
        worker = Thread(target=server.handle_request, daemon=True)
        worker.start()
        with closing(HTTPConnection(*server.server_address, timeout=25)) as client:
            client.request("GET", "/ledger/summary")
            response = client.getresponse()
            if response.status != 200:
                raise SystemExit("Ledger read failed")
            print(response.read().decode("utf-8"))
        worker.join()


if __name__ == "__main__":
    try:
        if sys.argv[1:] == ["seed"]:
            query(SEED)
        elif sys.argv[1:] == ["read"]:
            read()
        else:
            raise SystemExit("Usage: python3 ledger.py seed|read")
    except (OSError, HTTPException, subprocess.SubprocessError):
        raise SystemExit("Ledger operation failed") from None
