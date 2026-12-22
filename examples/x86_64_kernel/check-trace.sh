#!/bin/sh
# Negative controls from a verified raw QEMU exception trace.
set -eu
trace=${1:?path to a development.trace or decompressed repeat trace}
check=$(dirname "$0")/fault.awk
awk -f "$check" "$trace"
for edit in 's/CR0=80010011/CR0=80000011/' 's/00000fff$/000000ff/' \
    's/v=0e e=0003/v=0e e=0002/' 's/CR2=ffffffff80001000/CR2=ffffffff80002000/'; do
    if sed "$edit" "$trace" | awk -f "$check"; then
        echo "accepted altered trace: $edit" >&2
        exit 1
    fi
done
if cat "$trace" "$trace" | awk -f "$check"; then exit 1; fi
