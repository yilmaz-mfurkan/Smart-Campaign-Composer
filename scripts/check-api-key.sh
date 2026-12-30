#!/bin/sh
# Proves where the Claude API key and the model can come from: only from .env, and only into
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
export ANTHROPIC_API_KEY=key-from-host-shell CLAUDE_MODEL=model-from-host-shell

# `config` prints the final configuration of every container.
if docker compose config | grep -q from-host-shell; then
  fail "a key or model in the host shell reaches a container"
fi

printf 'ANTHROPIC_API_KEY=key-from-env-file\nCLAUDE_MODEL=model-from-env-file\n' >.env
services=$(docker compose config |
  awk '/^  [a-z]+:$/ { service = $1 } /from-(env-file|host-shell)/ { print service, $2 }')
want="api: key-from-env-file
api: model-from-env-file"
[ "$services" = "$want" ] ||
  fail "want only the api to receive the key and the model from .env, got: $services"

echo "ok  	Claude API key and model are read only from .env, only by the api"
