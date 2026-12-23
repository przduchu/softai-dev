# softai-dev — Janusz: lokalny agent-koder (Go + Ollama)

Natywny agent CLI w Go (`softai-cli`) pracujący na **lokalnym** LLM (Ollama, domyślnie `qwen2.5:7b`; `/model 14` → coder) —
interaktywna pętla agentyczna w stylu claude-code: operator pisze po ludzku, Janusz sam decyduje
o użyciu narzędzi (odczyt/zapis plików, komendy build, git), z twardymi bezpiecznikami.

## Słowa kluczowe

SoftAI, softai-dev, softai-cli, Janusz, agent-koder, coding agent, local coding agent, lokalny agent, asystent programisty, pair programming, Ollama, qwen, qwen2.5, local LLM, lokalny LLM, self-hosted, offline AI, Go, Golang, CLI, REPL, MCP, Redis, Tailscale, git, GitHub, gh, developer tools, narzędzia deweloperskie, code assistant, agentic, Bubble Tea.

## Struktura (GoF, #5)

```
cmd/softai-cli/main.go     — konfiguracja + wiring + banner
internal/cli/brain.go      — AgentBrain (Strategy: wymienny backend LLM) + typy protokołu
internal/cli/agent.go      — RunSession: pętla REPL (Think -> narzędzia -> wynik), limity rund/kontekstu
internal/cli/tools.go      — rejestr narzędzi + executeTool (Adapter/ACL) + fallback-parser JSON (Facade)
internal/cli/toolsafety.go — polityka: sandbox zapisu (WorkRoot), allowlista run_command, git read-only vs mutacje
internal/cli/fsscan.go     — fuzzy-znajdowanie katalogów (Levenshtein, fast/deep scan)
internal/cli/search.go     — grep_content / glob_files
internal/cli/memory.go     — save_memory / recall_memory (per wątek ~/.softai/threads/<id>/memory)
internal/cli/softai.go     — wątki CLI: ~/.softai, /thread new|switch|list
internal/cli/sessions.go   — trwałość historii sesji (+ history.json wątku)
internal/cli/chatlisten.go — nasłuch agent:chat (Redis Streams, opt-in)
internal/cli/webfetch.go   — web_fetch
internal/cli/github_cli.go — GitHub przez gh CLI (odczyt + mutacje z Guard)
internal/cli/preview.go    — podgląd diff przy approve zapisu
internal/cli/commands.go   — komendy slash (/model /think /compact /session /budget /compose /history)
internal/cli/registry.go   — rejestr narzędzi z klasą ryzyka (read|network|mutate)
internal/cli/extratools.go — narzędzia C2/C3/C4 włączane przez agent.tools_extra
internal/cli/codesearch.go — code_search: rg, inaczej grep_content
internal/cli/browser.go    — browser_snapshot / browser_open
internal/cli/mcp.go        — klient MCP stdio (opt-in mcp.servers)
internal/cli/antiloop.go   — blokada powtórzonych wywołań narzędzi
internal/cli/model_alias.go — skróty 7B/14B i ~/.softai/active_model
internal/cli/ollama_errors.go / ollama_warmup.go — błędy HTTP i preload modelu
internal/cli/pathfix.go    — poprawki ścieżek z halucynacji modelu
internal/cli/thread_history.go — search_thread_history
internal/tui/compose.go    — edytor promptu (Bubble Tea)
internal/tui/history.go    — przeglądarka historii sesji
internal/github/auth.go    — JWT RS256 GitHub App (ROADMAP: tryb serwerowy webhook)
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
| `run_command` | build/testy/inspekcja | allowlista: `go`, `staticcheck`, `golangci-lint`, `cmake`, `ctest`, `mvn`, `python3`, ls\|dir, …; bez git/gh; find bez `-exec`/`-delete` |
| `execute_git_command` | git (+opcjonalny `repo` → `git -C`) | read-only wolne; **mutacje: Guard AUTO/TRUSTED** |
| `github_issues` | odczyt issues/PR/diff/checks/`gh auth status` | wymaga `gh auth login` (Win/Linux/macOS) |
| `github_write` | `pr_create`, `issue_create`, `comment`, `pr_merge` | **Guard** jak mutacje git |
| `save_memory`, `recall_memory` | pamięć faktów **per wątek** | `~/.softai/threads/<id>/memory` |
| `search_thread_history` | szukaj w historii rozmowy wątku | gdy „pamiętasz ostatnią listę…” |
| `web_fetch` | pobranie URL | timeout 20s; SSRF: blokada localhost / link-local / metadata |
| `web_search` | DuckDuckGo HTML (2C, `tools_extra=search`) | network |
| `code_search` | `rg` lub fallback `grep_content` | read |
| `browser_snapshot` | title/nagłówki/linki strony | network + SSRF |
| `browser_open` | systemowa przeglądarka | **Guard** (mutate) |
| `mcp_call` | MCP stdio (`mcp.servers`, opt-in) | **Guard** |

Komendy CLI: `/compose` `/history` `/help` `/thread` `/model` `/think` `/compact` `/session` `/budget N`.

### SoftAI Compose / History (TUI, cross-OS)

| Komenda | Co robi |
|---|---|
| `/compose` | Pełnoekranowy edytor promptu (Bubble Tea): multi-line, PL/Unicode, numery linii, scroll, draft w `~/.softai/drafts/`, `Ctrl+E` → `$EDITOR`/`notepad` |
| `/compose last` | Edytuj ostatni wysłany prompt |
| `/history` | Przewiń całą historię sesji od początku (`g`/`G`, `/` szukaj) |

Działa na macOS / Linux / Windows (ten sam kod; `./rebuild.sh --all`). Wymaga terminala z ANSI (Windows Terminal zalecany).

### Wątki (`~/.softai`)

```
~/.softai/
  active_thread
  threads/<id>/
    meta.json
    history.json
    memory/MEMORY.md   # indeks w prompcie
    memory/<fakt>.md   # treść (recall_memory)
```

`/thread new analiza-x Tytuł` · `/thread switch analiza-x` · `/thread list` · `/thread rename …`

### Poziomy autonomii

| Poziom | Komenda | Zachowanie |
|---|---|---|
| `manual` | `/mode manual` | każde narzędzie za potwierdzeniem |
| `auto` | `/mode auto` | Guard: mutacje git/github + zapis poza `work_root` |
| `trusted` | `/mode trusted` | zapis wszędzie OK; git/github mutacje nadal pytają |
| `full` | `/mode full` | zero pytań (także git/github) |

Start: `agent.start_mode=auto` (lub trusted/full) w `config.properties`. W sesji: `/mode ?` albo
Ctrl+T (cykl poziomów; przy `ui.simple_input=1` tylko `/mode …`). Wyniki narzędzi wchodzą rolą
`tool` (nie `user`) — treść plików to dane, nie polecenia (#1). Limit 100 rund narzędziowych na
zapytanie + budżet kontekstu (#2). Błędy Ollamy (HTTP/JSON) są pokazywane wprost (#3).

## Konfiguracja

`config.properties` (lokalny, poza gitem — wzorzec w `config.properties.example`):
`ollama.url` (default `http://localhost:11434/api/chat` — **wspólna instancja z traderem; używać po
godzinach sesji; dedykowany port 11435 przy drugim GPU — issue #7**), `ollama.model`,
`agent.system_prompt`, `agent.work_root` (sandbox zapisu), `agent.documents_root` (rewrite `documents/`),
`redis.url` (primary, zwykle LAN Fedora), `redis.url_fallback` (Tailscale host `fedora`),
`agent.tools_extra` (`search,browser` lub `all`), `mcp.servers`, `ui.show_think`,
`github.app_id`, `github.private_key_path`.

### Zależności zewnętrzne

| Narzędzie | Potrzebne do | OS |
|---|---|---|
| Go ≥ 1.24 | build | Win/Linux/macOS |
| Ollama | LLM | dowolny host z API |
| `gh` | GitHub read/write | Win/Linux/macOS (`gh auth login`) |
| `rg` (opcjonalnie) | szybszy `code_search` | Win/Linux/macOS |
| Redis (opcjonalnie) | heartbeat / agent:chat | LAN/Tailscale |
| Node/`npx` (opcjonalnie) | serwery MCP | gdy `mcp.servers=…` |

CI: GitHub Actions — test + build matrix 6× OS/arch (`.github/workflows/ci.yml`).

### Redis (LAN → Tailscale)

Przy starcie CLI robi krótki `Ping` na `redis.url`, a gdy LAN niedostępny — na `redis.url_fallback`.
Banner pokazuje realny status (`ONLINE (addr)` / `ONLINE (addr, tailscale)` / `OFFLINE`).
Brak Redisa nie blokuje CLI (brak tylko heartbeatu / nasłuchu `agent:chat`).

## Szybki start (macOS / Linux)

```bash
./rebuild.sh --pull          # testy + binarka natywna
gh auth login                # raz — GitHub dla Janusza
./softai-cli
# albo: ./run-janusz.sh
```

Cross-build wszystkich OS: `./rebuild.sh --all` → `dist/softai-cli-{darwin,linux,windows}-{amd64,arm64}`.

## Windows

```powershell
.\rebuild.ps1 -Pull
gh auth login
.\softai-cli.exe
# cross: .\rebuild.ps1 -All
```

Wymagania: Go ≥ 1.24, Ollama, Redis :6379 (opcjonalny), **GitHub CLI (`gh`)** w PATH + `gh auth login`.

Ollama HTTP: dial 15s / nagłówki 15 min / stream 25 min; przy starcie `ollama.warmup=1` ładuje model do VRAM.
Opcjonalnie: `ollama.timeout_*_s`, `ollama.warmup=0` żeby pominąć preload.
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
