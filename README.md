# softai-dev — Janusz: lokalny agent-koder (Go + Ollama)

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
internal/cli/search.go     — grep_content / glob_files
internal/cli/memory.go     — save_memory / recall_memory (~/.janusz/memory)
internal/cli/sessions.go   — trwałość historii sesji
internal/cli/chatlisten.go — nasłuch agent:chat (Redis Streams, opt-in)
internal/cli/webfetch.go   — web_fetch
internal/cli/preview.go    — podgląd diff przy approve zapisu
internal/github/auth.go    — JWT RS256 GitHub App (na potrzeby trybu serwerowego — ROADMAP)
internal/mesh/connect.go   — Redis: LAN primary → Tailscale fallback + Ping przy starcie
internal/mesh/heartbeat.go — obecność w Redis roju (agent:heartbeat:janusz, TTL 30s)
```

## Narzędzia agenta

| Narzędzie | Działanie | Bezpiecznik |
|---|---|---|
| `list_directory`, `read_file` | inspekcja plików | read_file z capem 64 KB (#2) |
| `find_nearby_directory`, `deep_scan_directories` | LIKE (literówki) katalogi+pliki; HOME→Documents→pr→CWD | limit czasu/głębokości (szybki / deep) |
| `grep_content`, `glob_files` | wyszukiwanie w treści / po nazwach | glob z capem ścieżek |
| `write_file`, `edit_file` | zapis / punktowa edycja (unikalny old→new) | sandbox `agent.work_root`; poza nim — potwierdzenie operatora |
| `run_command` | build/testy/inspekcja | allowlista (go, ls, cat, grep, find, head, tail, wc, make); find bez `-exec`/`-delete`; timeout 120 s |
| `execute_git_command` | git (+opcjonalny `repo` → `git -C`) | read-only wolne; **mutacje zawsze potwierdza operator, także w AUTO** |
| `github_issues` | issues/PR przez `gh` CLI | read-only |
| `save_memory`, `recall_memory` | pamięć trwała faktów | treść = fakty z przeczytanych plików |
| `web_fetch` | pobranie URL | timeout 20s; SSRF: blokada localhost / link-local / metadata |

### Poziomy autonomii

| Poziom | Komenda | Zachowanie |
|---|---|---|
| `manual` | `/mode manual` | każde narzędzie za potwierdzeniem |
| `auto` | `/mode auto` | Guard: mutacje git + zapis poza `work_root` |
| `trusted` | `/mode trusted` | zapis wszędzie OK; git mutacje nadal pytają |
| `full` | `/mode full` | zero pytań (także git) |

Start: `agent.start_mode=auto` (lub trusted/full) w `config.properties`. W sesji: `/mode ?` albo
Ctrl+T (cykl poziomów; przy `ui.simple_input=1` tylko `/mode …`). Wyniki narzędzi wchodzą rolą
`tool` (nie `user`) — treść plików to dane, nie polecenia (#1). Limit 15 rund narzędziowych na
zapytanie + budżet kontekstu (#2). Błędy Ollamy (HTTP/JSON) są pokazywane wprost (#3).

## Konfiguracja

`config.properties` (lokalny, poza gitem — wzorzec w `config.properties.example`):
`ollama.url` (default `http://localhost:11434/api/chat` — **wspólna instancja z traderem; używać po
godzinach sesji; dedykowany port 11435 przy drugim GPU — issue #7**), `ollama.model`,
`agent.system_prompt`, `agent.work_root` (sandbox zapisu), `agent.documents_root` (rewrite `documents/`),
`redis.url` (primary, zwykle LAN Fedora), `redis.url_fallback` (Tailscale host `fedora`),
`github.app_id`, `github.private_key_path`.

### Redis (LAN → Tailscale)

Przy starcie CLI robi krótki `Ping` na `redis.url`, a gdy LAN niedostępny — na `redis.url_fallback`.
Banner pokazuje realny status (`ONLINE (addr)` / `ONLINE (addr, tailscale)` / `OFFLINE`).
Brak Redisa nie blokuje CLI (brak tylko heartbeatu / nasłuchu `agent:chat`).

## Szybki start

```bash
go build ./... && go vet ./...       # build
./pull-models.sh                     # modele (qwen2.5-coder)
go run ./cmd/softai-cli              # start (config.properties w katalogu bieżącym)
```

Wymagania: Go ≥ 1.24, Ollama (lokalny stack tradera lub własna), Redis :6379 (opcjonalny — bez niego
brak tylko heartbeatu), `gh` CLI dla operacji GitHub.

Ollama HTTP: dial 10s / nagłówki 60s / cały stream max 3 min (brak wiszenia przy niedostępnej Ollamie).
Fuzzy-find zwraca wynik tylko przy sensownym dopasowaniu (substring lub Levenshtein ≤ progu) — nie
podrzuca odległego „najlepszego” missa.

```bash
go test ./...    # unit: safety, SSRF, fuzzy, Redis Connect OFFLINE
```

## ROADMAP

- Tryb GitHub App Server (webhook :8080, code-review PR-ów lokalną Ollamą) — JWT gotowe (`internal/github`).
- Podpięcie pod `agent:chat:stream` roju (synchronizacja z Claude/Bardeen/Kyle).
- Uogólnione mapowanie ścieżek Windows↔WSL (dziś: prefiks `documents/` → `agent.documents_root`).
- Dedykowana instancja Ollama :11435 przypięta do drugiej karty GPU (#7).
