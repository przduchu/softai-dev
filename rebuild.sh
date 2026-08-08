#!/usr/bin/env bash
# Przebudowa softai-cli — lokalnie lub cross-OS do dist/.
# Użycie:
#   ./rebuild.sh              # binarka natywna ./softai-cli
#   ./rebuild.sh --pull       # + git pull
#   ./rebuild.sh --all        # dist/ dla darwin/linux/windows (amd64+arm64)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

echo "==> softai-dev rebuild ($(date '+%Y-%m-%d %H:%M:%S'))"
echo "    cwd: $ROOT"

PULL=0
ALL=0
for a in "$@"; do
  case "$a" in
    --pull|-p) PULL=1 ;;
    --all|-a)  ALL=1 ;;
  esac
done

if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "    branch: $(git branch --show-current 2>/dev/null || echo '?')"
  if [[ "$PULL" == "1" ]]; then
    echo "==> git pull --ff-only"
    git pull --ff-only
  fi
fi

echo "==> go test ./..."
go test ./...

echo "==> go vet ./..."
go vet ./...

echo "==> go build (native) → ./softai-cli"
go build -o softai-cli ./cmd/softai-cli
ls -lh softai-cli

if [[ "$ALL" == "1" ]]; then
  echo "==> cross-build → dist/"
  mkdir -p dist
  targets=(
    "darwin/amd64"
    "darwin/arm64"
    "linux/amd64"
    "linux/arm64"
    "windows/amd64"
    "windows/arm64"
  )
  for t in "${targets[@]}"; do
    os="${t%/*}"
    arch="${t#*/}"
    out="dist/softai-cli-${os}-${arch}"
    if [[ "$os" == "windows" ]]; then
      out="${out}.exe"
    fi
    echo "    $os/$arch → $out"
    GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -o "$out" ./cmd/softai-cli
  done
  ls -lh dist/
fi

echo
echo "Uruchom:     ./softai-cli"
echo "Cross-OS:    ./rebuild.sh --all"
echo "Windows:     rebuild.ps1  (lub dist/softai-cli-windows-amd64.exe)"
echo "GitHub CLI:  gh auth login   # wymagane dla github_issues / github_write"
