#!/bin/sh
set -eu

command -v awk >/dev/null
dir=/var/lib/report-example
install -d -m 0755 "$dir"
if [ ! -e "$dir/results.csv" ]; then
    umask 022
    printf '%s\n' 'build-01,ok' 'build-02,failed' 'build-03,ok' > "$dir/results.csv"
fi
test -s "$dir/results.csv"
