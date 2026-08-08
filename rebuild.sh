#!/usr/bin/env bash
# Przebudowa softai-cli (Janusz) — pull + testy + binarka.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

echo "==> softai-dev rebuild ($(date '+%Y-%m-%d %H:%M:%S'))"
echo "    cwd: $ROOT"

if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  BRANCH="$(git branch --show-current 2>/dev/null || echo '?')"
  echo "    branch: $BRANCH"
  if [[ "${1:-}" == "--pull" || "${1:-}" == "-p" ]]; then
    echo "==> git pull --ff-only"
    git pull --ff-only
  fi
fi

echo "==> go test ./..."
go test ./...

echo "==> go vet ./..."
go vet ./...

echo "==> go build -o softai-cli ./cmd/softai-cli"
go build -o softai-cli ./cmd/softai-cli

echo "==> OK: $ROOT/softai-cli"
ls -lh softai-cli
echo
echo "Uruchom:  ./softai-cli"
echo "Tip:      ./rebuild.sh --pull   # najpierw ściągnij main/develop"
