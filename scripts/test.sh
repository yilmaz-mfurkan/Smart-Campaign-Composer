#!/bin/sh
# Runs the full test suite in its own Compose project and always cleans up.
# Arguments are passed to `go test`, for example: scripts/test.sh -run Isolation
set -eu
cd "$(dirname "$0")/.."

# A project name per run keeps this apart from the running application and from
# other test runs. Containers, networks and the image are all named after it. The empty env file stops a local .env from changing the tests.
project="scc-test-$$"
compose() {
  docker compose --progress quiet --env-file /dev/null -p "$project" -f compose.test.yaml "$@"
}

cleanup() {
  compose down --volumes --rmi local --remove-orphans --timeout 0 >/dev/null 2>&1 ||
    echo "warning: could not clean up Compose project $project" >&2
}
trap cleanup EXIT
trap 'exit 130' INT TERM

./scripts/check-build-context.sh
./scripts/check-api-key.sh
./scripts/check-databases.sh

compose build --quiet tests
compose run --rm tests sh -c '
  unformatted=$(gofmt -l .)
  if [ -n "$unformatted" ]; then echo "not gofmt formatted: $unformatted"; exit 1; fi
  go vet ./... && go test -race -count=1 "$@"
' go-test "$@" ./...
