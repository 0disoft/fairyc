#!/usr/bin/env bash
# Exercise the installed SDK outside the compiler tree.
set -euo pipefail
kit=$(realpath "${1:?kit}")
engine=$(realpath "${2:?engine}")
web=$(realpath "${3:?Brownie tools/web}")
digest=${4:?independent review SHA256}
out=$(realpath -m "${5:?new output directory}")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$engine" "$tmp/engine"
mkdir "$tmp/web"
base="$kit/share/brownie/web370.json"
case ${6:-21} in
  21) review=$base ;;
  24) review="$kit/share/brownie/web370-24.json" ;;
  24-loader) review="$kit/share/brownie/web370-24-loader.json" ;;
  *) exit 2 ;;
esac
for file in $(jq -r '.brownie | keys[]' "$base"); do cp "$web/$file" "$tmp/web/"; done
cd "$tmp"
adapter="$kit/bin/fairyc-brownie"
reject() {
  if "$adapter" --web "$1" "$2" engine web rejected >log 2>&1; then exit 1; fi
  grep -F "$3" log
  test ! -e rejected
}
reject "$review" invalid "web review digest mismatch"
sed 's/-O1/-O3/;s/2\.2\.0/2.2.1/;s/verified-module/session/' "$review" >other.json
reject other.json "$(sha256sum other.json | cut -d' ' -f1)" "unsupported web review"
for file in engine/src/vm.fy engine/fairy.lock web/scalar.c web/target.json; do
  cp "$file" saved
  printf '\n' >>"$file"
  reject "$review" "$digest" "web input digest mismatch: ${file#*/}"
  mv saved "$file"
done
"$adapter" --web "$review" "$digest" engine web "$out"
(cd "$out"; jq -r '.sha256|to_entries[]|.value+"  "+.key' web-build.json | sha256sum --strict -c -)
