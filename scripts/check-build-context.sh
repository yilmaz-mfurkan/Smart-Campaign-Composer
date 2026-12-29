#!/bin/sh
# Proves that .dockerignore keeps sensitive files out of the Docker build
# context. It builds from a temporary folder with harmless stand-in files, so it
# never touches real secrets.
set -eu
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/context/cmd/api" "$tmp/context/internal" "$tmp/context/migrations" \
  "$tmp/context/ai-sessions" "$tmp/context/.git"
cp .dockerignore "$tmp/context/"

cd "$tmp/context"
printf 'FROM scratch\nCOPY . /\n' >"$tmp/Dockerfile"
touch .env .env.local ai-sessions/session.jsonl .git/config notes.txt server.key \
  cmd/.env cmd/api/.env.production internal/client.pem \
  go.mod go.sum cmd/api/main.go internal/code.go migrations/00001.sql

# The stand-in .git folder is not a repository, so buildx must not inspect it.
BUILDX_GIT_INFO=false docker build --quiet --file "$tmp/Dockerfile" --output "type=local,dest=$tmp/out" . >/dev/null
cd "$tmp/out"

expected="./cmd/api/main.go
./go.mod
./go.sum
./internal/code.go
./migrations/00001.sql"
actual=$(find . -type f | LC_ALL=C sort)
if [ "$actual" != "$expected" ]; then
  printf 'FAIL: unexpected Docker build context\nexpected:\n%s\nactual:\n%s\n' "$expected" "$actual"
  exit 1
fi
echo "ok  	Docker build context contains only source code"
