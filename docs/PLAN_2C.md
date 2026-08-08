# Plan 2C — parity narzędzi / wyszukiwanie / interakcja z modelem (OSOBNY EPIC)

Status: **WDROŻONE w feat/2c** (C1–C6 w kodzie; MCP opt-in; browser = snapshot+open, bez CDP).
Cel: Janusz CLI zbliża się do rąk Cursor (wiele narzędzi, search, bogatsza pętla z modelem),
nadal cross-platform (Win/Linux/macOS), bez wciągania całego IDE.

## Zakres (co wchodzi w 2C)

### C1. Warstwa narzędzi (plugin / registry)
- Rejestr tooli poza monolittem `tools.go`: `internal/tools/<name>/` + manifest JSON (name, schema, risk: read|mutate|network).
- Dynamiczne ładowanie allowlisty z config (`agent.tools_extra=browser,search`).
- Jednolity Guard: risk=mutate → RequiresConfirmation jak git/github_write.

### C2. Wyszukiwanie (web + kod)
- `web_search` — provider za adapterem (np. Brave/SearxNG/DuckDuckGo HTML); wynik = lista linków+snippet, potem `web_fetch`.
- `code_search` — ripgrep-first gdy `rg` w PATH, fallback obecny `grep_content`; semantyka „jak Cursor search”.
- Budżet: max wyników, timeout, brak SSRF (reuse webfetch blocklist).

### C3. Browser (read-heavy, potem interakcja)
- Faza 1: headless fetch + accessibility tree (chromedp / playwright-go) — snapshot tekstowy URL.
- Faza 2: click/type/select z Guard (mutate) i allowlistą domen z config.
- Nie MCP Cursor — własny driver w procesie CLI (portowalny).

### C4. MCP client (opcjonalnie)
- Minimalny klient MCP stdio: config `mcp.servers=…` → tool namespaced `mcp.<server>.<tool>`.
- Opt-in; domyślnie wyłączone. Mutacje MCP = Guard.

### C5. Interakcja z modelem AI przez CLI
- `/model list|set <name>` — przełączanie Ollama bez restartu.
- `/think on|off` — pokazywanie/ukrywanie streamu.
- `/compact` — streszczenie historii (LLM) + trim.
- Sesje nazwane: `/session new|list|load <id>` (rozszerzenie `sessions.go`).
- Multi-turn tool loop bez zmian protokołu (już jest); dodać **budget UI** (rund/tokenów w bannerze).
- Opcjonalnie drugi backend (OpenAI-compatible) za `AgentBrain` Strategy — nie tylko Ollama.

### C6. Cross-OS twardo
- Pathy tylko przez `filepath` / `os.UserHomeDir` (już kierunek).
- Testy CI: `GOOS=windows/linux/darwin` build matrix (GitHub Actions).
- Docs: tabela zależności zewnętrznych (`gh`, `rg`, browser runtime).

## Poza zakresem 2C
- Pełny GitHub App Server / webhook review (osobny ROADMAP).
- Canvas / image gen / Cursor Automations.
- Podmiana Ollamy na chmurę jako default.

## Kolejność dostarczania (proponowana)
1. C1 registry + C5 `/model` `/session` (niski risk, duży UX)
2. C2 web_search + code_search
3. C3 browser faza 1 (snapshot)
4. C4 MCP opt-in
5. C3 faza 2 (interakcja) + CI matrix

## Kryteria ukończenia
- Te same binarki z `rebuild.sh --all` / `rebuild.ps1 -All`.
- Mutacje sieciowe/PR/browser zawsze za Guard poza FULL.
- CANON + README zaktualizowane; testy unit na registry i SSRF/search caps.
