#!/usr/bin/env bash
# Uruchom Janusza tak, żeby po exit z CLI zniknął też shell
# (a przy ustawieniu terminala „Close window when shell exits” — całe okno).
#
# Użycie:
#   ./run-janusz.sh
#   # albo w nowej karcie Terminal.app:
#   # open -a Terminal "$(pwd)/run-janusz.sh"
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"
if [[ ! -x ./softai-cli ]]; then
  echo "Brak softai-cli — buduję…"
  ./rebuild.sh
fi
# exec = Janusz zastępuje ten shell; gdy wyjdzie, sesja się kończy.
exec ./softai-cli
