#!/bin/bash
set -eu
cd "$(dirname "$0")/.."
root="$PWD"
d=$(mktemp -d /tmp/sgbench-XXXXXXXX)
trap 'rm -f "$d/.tools/"{local-mqtt,test-linux,parse-usepi} "$d"/reports/parallel-*.log "$d/lab_linux.py" "$d/run-lab.sh";rmdir "$d/.tools" "$d/reports" "$d"' EXIT
mkdir -p "$d/.tools" "$d/reports"
cp .tools/{local-mqtt,test-linux,parse-usepi} "$d/.tools/"
cp lab_linux.py run-lab.sh "$d"
cd "$d"
ret=0
bash run-lab.sh cycle || ret=$?
cp reports/parallel-*.log "$root/reports/"
exit $ret
