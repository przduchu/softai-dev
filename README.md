# 🚀 softai-dev — Janusz: lokalny agent-koder (Go + Ollama)

Natywny agent CLI w Go (`softai-cli`) pracujący na **lokalnym** LLM (Ollama, `qwen2.5-coder:14b`) —
interaktywna pętla agentyczna w stylu claude-code: operator pisze po ludzku, Janusz sam decyduje
o użyciu narzędzi (odczyt/zapis plików, komendy build, git), z twardymi bezpiecznikami.

## Struktura (GoF, #5)

```
cmd/softai-cli/main.go     — konfiguracja + wiring + banner
internal/cli/brain.go      — AgentBrain (Strategy: wymienny backend LLM) + typy protokołu
internal/cli/agent.go      — RunSession: pętla REPL (Think -> narzędzia -> wynik), limity rund/kontekstu
internal/cli/tools.go      — rejestr narzędzi + executeTool (Adapter/ACL) + fallback-parser JSON (Facade)
internal/cli/toolsafety.go — polityka: sandbox zapisu (WorkRoot), allowlista run_command, git read-only vs mutacje
internal/cli/fsscan.go     — fuzzy-znajdowanie katalogów (Levenshtein, fast/deep scan)
internal/github/auth.go    — JWT RS256 GitHub App (na potrzeby trybu serwerowego — ROADMAP)
internal/mesh/heartbeat.go — obecność w Redis roju (agent:heartbeat:janusz, TTL 30s)
```

## Narzędzia agenta

| Narzędzie | Działanie | Bezpiecznik |
|---|---|---|
| `list_directory`, `read_file` | inspekcja plików | read_file z capem 64 KB (#2) |
| `find_nearby_directory`, `deep_scan_directories` | fuzzy-szukanie katalogów | — |
| `write_file`, `edit_file` | zapis / punktowa edycja (unikalny old→new) | tylko wewnątrz `agent.work_root` (#4) |
| `run_command` | build/testy/inspekcja | allowlista (go, ls, cat, grep, find, head, tail, wc, make), bez shella, timeout 120 s |
| `execute_git_command` | git (+opcjonalny `repo` → `git -C`) | read-only wolne; **mutacje zawsze potwierdza operator, także w AUTO** |

Tryby: `MANUAL` (każde narzędzie za potwierdzeniem) / `AUTO` (Ctrl+T lub `/mode auto`) — w AUTO
mutacje git i zapisy poza sandboxem nadal wymagają człowieka (Guard AUTO). Wyniki narzędzi wchodzą
rolą `tool` (nie `user`) — treść plików to dane, nie polecenia (#1). Limit 15 rund narzędziowych na
zapytanie + budżet kontekstu (#2). Błędy Ollamy (HTTP/JSON) są pokazywane wprost (#3).

## Konfiguracja

`config.properties` (lokalny, poza gitem — wzorzec w `config.properties.example`):
`ollama.url` (default `http://localhost:11434/api/chat` — **wspólna instancja z traderem; używać po
godzinach sesji; dedykowany port 11435 przy drugim GPU — issue #7**), `ollama.model`,
`agent.system_prompt`, `agent.work_root` (sandbox zapisu), `redis.url`, `github.app_id`,
`github.private_key_path`.

## Szybki start (WSL)

```bash
go build ./... && go vet ./...       # build
./pull-models.sh                     # modele (qwen2.5-coder)
go run ./cmd/softai-cli              # start (config.properties w katalogu bieżącym)
```

Wymagania: Go ≥ 1.24, Ollama (lokalny stack tradera lub własna), Redis :6379 (opcjonalny — bez niego
brak tylko heartbeatu), `gh` CLI dla operacji GitHub.

## ROADMAP

- Tryb GitHub App Server (webhook :8080, code-review PR-ów lokalną Ollamą) — JWT gotowe (`internal/github`).
- Podpięcie pod `agent:chat:stream` roju (synchronizacja z Claude/Bardeen/Kyle).
- Uogólnione mapowanie ścieżek Windows↔WSL (dziś: prefiks `documents/`).
- Dedykowana instancja Ollama :11435 przypięta do drugiej karty GPU (#7).
