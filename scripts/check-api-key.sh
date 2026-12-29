#!/bin/sh
# Proves where the Claude API key can come from: only from .env, and only into
# the api container. It uses a temporary copy, so it never reads the real .env.
set -eu
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp compose.yaml "$tmp/"
cd "$tmp"

fail() {
  echo "FAIL: $1"
  exit 1
}
export ANTHROPIC_API_KEY=key-from-host-shell

# `config` prints the final configuration of every container.
if docker compose config | grep -q key-from-host-shell; then
  fail "a key in the host shell reaches a container"
fi

echo "ANTHROPIC_API_KEY=key-from-env-file" >.env
services=$(docker compose config |
  awk '/^  [a-z]+:$/ { service = $1 } /key-from-(env-file|host-shell)/ { print service, $2 }')
[ "$services" = "api: key-from-env-file" ] ||
  fail "want only the api to receive the key from .env, got: $services"

echo "ok  	Claude API key is read only from .env, only by the api"
