#!/bin/sh
# Run outside the checkout with an authenticated archive hash.
set -eu
archive=${1:?archive}
digest=${2:?expected sha256}
out=${3:?new absolute results directory}
case "$out" in /*) ;; *) exit 2;; esac
case "$digest" in *[!0-9a-f]*) exit 2;; esac
test "${#digest}" -eq 64
actual=$(sha256sum <"$archive")
test "${actual%% *}" = "$digest" || { echo 'Archive digest mismatch' >&2; exit 1; }
root=$(mktemp -d "${FAIRYC_INSTALL_ROOT:-${TMPDIR:-/tmp}}/fairyc-consumer.XXXXXXXX")
trap 'rm -rf -- "$root"' EXIT
trap 'exit 1' HUP INT TERM
tar -xzf "$archive" -C "$root"
node "$root/tools/consumer-v4/run.mjs" "$out"
