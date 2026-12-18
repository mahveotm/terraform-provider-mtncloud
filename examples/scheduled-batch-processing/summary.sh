#!/bin/sh
set -eu

awk -F, '
    NF != 2 || $1 == "" || ($2 != "ok" && $2 != "failed") { invalid = 1; exit }
    $2 == "failed" { failures++ }
    END {
        if (invalid || !NR) exit 1
        printf "total=%d ok=%d failed=%d\n", NR, NR - failures, failures
    }
' /var/lib/report-example/results.csv
