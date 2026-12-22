#!/bin/sh
# Use authenticated archive digests. Each installation lives in an empty slot.
set -eu
old=${1:?previous kit}
current=${3:?candidate kit}
out=${5:?fresh absolute directory}
case "$out" in /*) ;; *) exit 2;; esac
mkdir "$out" "$out/evidence" "$out/evidence/external" "$out/slot"
export FAIRYC_INSTALL_ROOT="$out/slot"
install_kit() {
    sh "$(dirname "$0")/run-linux.sh" "$1" "$2" "$out/$3" || return 1
    rmdir "$FAIRYC_INSTALL_ROOT" || return 1
    mkdir "$FAIRYC_INSTALL_ROOT"
}
install_kit "$old" "$2" before
rc=0
( set -e; install_kit "$current" "$4" evidence/local ) || rc=1
install_kit "$old" "$2" restored
rmdir "$FAIRYC_INSTALL_ROOT"
exit "$rc"
