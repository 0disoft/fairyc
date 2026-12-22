#!/usr/bin/env bash
set -euo pipefail
out=${1:?new absolute directory}
[[ "$out" == /* && -z "$(git status --porcelain)" ]]
mkdir "$out"
git rev-parse HEAD >"$out/revision"
trap 'if [[ -f "$out/revision" ]]; then mv "$out/revision" "$out/failed"; fi' EXIT
export CGO_ENABLED=0
go test -mod=readonly -count=1 ./.github/scripts/evidence
go vet -mod=readonly ./...
CGO_ENABLED=1 go test -race -mod=readonly -count=1 ./internal/contractstate
go test -mod=readonly -count=1 -timeout 75m -json ./... |
  tee "$out/tests.jsonl" | go run ./.github/scripts/evidence linux >"$out/linux.log"
[[ -z "$(git status --porcelain)" ]]
git rev-parse HEAD | cmp - "$out/revision"
mv "$out/revision" "$out/passed"
