#!/bin/sh
# Runs every pre-commit check in parallel: the fast, offline half of
# `make check`. Tests, govulncheck and golangci-lint stay in `make check` and
# `make lint`, which CI runs on every pull request.

logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT

run() {
  name=$1
  shift
  ("$@" >"$logs/$name.log" 2>&1 || touch "$logs/$name.failed") &
}

# gofmt -l exits 0 when it finds something, so fail on any output.
# shellcheck disable=SC2016
run gofmt sh -c 'out=$(git ls-files -z "*.go" | xargs -0 gofmt -l) && [ -z "$out" ] || { echo "$out"; exit 1; }'
run tidy go mod tidy -diff
run vet go vet ./...
run fix go fix -diff ./...
wait

status=0
for failed in "$logs"/*.failed; do
  [ -e "$failed" ] || continue
  name=$(basename "$failed" .failed)
  echo "✖ $name failed:"
  cat "$logs/$name.log"
  echo
  status=1
done
exit $status
