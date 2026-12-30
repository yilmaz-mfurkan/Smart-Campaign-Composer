#!/bin/sh
# Proves that every service uses its own database and user. The tests of the
# isolation between the databases do not see which one a service is given. It uses a
# temporary copy, so it never reads the real .env.
set -eu
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp compose.yaml "$tmp/"
cd "$tmp"

expected="api: postgres://app:app@postgres:5432/app
provider: postgres://provider:provider@postgres:5432/provider
setup: postgres://app:app@postgres:5432/app
worker: postgres://app:app@postgres:5432/app"
# Every value that is a database address, whatever the variable is called.
actual=$(docker compose config |
  awk '/^  [a-z]+:$/ { service = $1 } /postgres:\/\// { print service, $2 }' | LC_ALL=C sort)
if [ "$actual" != "$expected" ]; then
  printf 'FAIL: unexpected databases\nexpected:\n%s\nactual:\n%s\n' "$expected" "$actual"
  exit 1
fi
echo "ok  	Every service uses its own database"
