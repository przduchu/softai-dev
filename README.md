# 🚀 softai-dev — Autonomous Hybrid Coding Assistant Infrastructure & CLI

Repository zawierające kompletną infrastrukturę oraz natywny, wysokowydajny program agentski w języku Go (`softai-cli`). System został zaprojektowany w architekturze hybrydowej (Dual-Mode): działa jako interaktywne CLI dla dewelopera oraz jako autonomiczny serwer sieciowy (Event-Driven Daemon) zintegrowany z ekosystemem GitHuba i lokalną szyną danych Redis roju Sovereign.

Aplikacja jest całkowicie odizolowana od infrastruktury produkcyjnej tradera, minimalizując ryzyko kontencji zasobów sprzętowych oraz konfliktów portów.

---

## 🛠️ Architektura i Wzorce Projektowe (GoF & DDD)

Zgodnie z najwyższymi standardami kanonu inżynieryjnego (`ENGINEERING_CANON.md`), kod CLI został ustrukturyzowany z wykorzystaniem sprawdzonych wzorców projektowych:
1. **Strategy (Strategia):** Silnik wnioskowania Ollamy (`AgentBrain`) jest wymiennym komponentem pod wspólnym interfejsem. Pozwala na dynamiczną zmianę modeli (np. z `qwen2.5-coder:14b` na wersje lżejsze) bez modyfikacji logiki sterującej.
2. **Facade (Fasada) & Parser:** Pancerne filtry wycinające znaczniki Code Markdown (`` ```json ``) oraz głęboki skaner tekstu, który lokalizuje klamry `{}` w dowolnym miejscu wypowiedzi LLM, izolując intencję narzędziową od ludzkiego komentarza.
3. **Adapter:** Funkcja `executeTool` mapuje abstrakcyjne zapytania struktur JSON LLM na rzeczywiste wywołania systemowe (POSIX, Git API, Web HTTP), implementując wzorzec Anti-Corruption Layer (ACL).

---

## 🧠 Pełna Specyfikacja Funkcjonalna

### 1. Interaktywny Terminal Dewelopera (CLI Mode)
* **Prawdziwa Autonomia (Native Function Calling):** Agent nie potrzebuje sztywnych slash-komend. Analizuje język naturalny i samodzielnie decyduje o uruchomieniu odpowiednich narzędzi systemowych w tle.
* **Obsługa `liner` (Anti-Escape Engine):** Pełne wsparcie dla strzałek na klawiaturze (lewo/prawo/góra/dół), edycji tekstu w locie za pomocą Backspace/Delete oraz historii komend (Strzałka w Górę). Surowe kody ucieczki terminala (`^[[D`) są filtrowane i nigdy nie zanieczyszczają promptu LLM.
* **WSL Path Autocorrection:** Wbudowany system automatycznego mapowania ścieżek Windows/WSL. Gdy model próbuje odwołać się do relatywnej ścieżki (np. `documents/pr/trader`), Go przezroczystie konwertuje ją na punkt montowania `/mnt/c/Users/przem/Documents/pr/trader`.

### 2. Automatyzacja Szyny Danych (Redis Mesh)
* **Presence Mesh:** Narzędzie automatycznie wstrzykuje do pamięci współdzielonej Redis klucz obecności `agent:heartbeat:softai` o krótkim czasie życia (TTL 30s), meldując status `ONLINE` do globalnego watchdoga nadzoru.
* **Rój Asynchroniczny:** Możliwość podpięcia pod strumienie `agent:chat:stream` oraz historię konwersacji roju w celu synchronizacji wiedzy z pozostałymi agentami (Claude, Kyle, Bardeen, Tim).

### 3. Ekosystem GitHub (Dual Auth Pattern)
* **Tryb CLI (Natywny):** Wykorzystuje zalogowaną instancję `gh CLI` w WSL, automatycznie dziedzicząc uprawnienia i klucze dewelopera dla poleceń sieciowych (pełne wsparcie dla `git pull origin` oraz `git push origin`).
* **Tryb GitHub App Server:** CLI uruchamia w tle lekki serwer HTTP nasłuchujący na porcie `:8080/webhook`. Po zarejestrowaniu bota w panelu deweloperskim i wystawieniu portu na świat (np. via ngrok), aplikacja potrafi natychmiastowo przechwytywać zdarzenia `pull_request` czy `issue_comment`, generować dla nich asynchroniczne Code Review przy użyciu lokalnej Ollamy i odsyłać werdykty prosto do chmury GitHub.

---

## 📦 Zależności i Wymagania Systemowe

### Wymagania Środowiskowe
* **Go** (Wersja >= 1.22.5)
* **Docker** + **NVIDIA Container Toolkit** (dla sprzętowej akceleracji kontenera Ollama)
* **GitHub CLI (`gh`)** — autoryzowane w terminalu WSL (dla operacji Git/PR w trybie CLI)
* **Redis** (Uruchomiony w ramach lokalnego stacku, port `6379`)

### Biblioteki Go (Zarządzane automatycznie przez go.mod)
1. `github.com/peterh/liner` — Interaktywna linia komend, historia i obsługa terminala raw.
2. `github.com/redis/go-redis/v9` — Wysokowydajny klient szyny danych i heartbeatów roju.
3. `github.com/golang-jwt/jwt/v5` — Standard kryptograficzny RS256 do autoryzacji tokenów GitHub App.
4. `github.com/magiconair/properties` — Parser plików konfiguracyjnych `.properties`.

---

## 🚀 Szybki Start

### Krok 1: Podniesienie Kontenera Ollama (Port 11435)
Infrastruktura `softai-dev` działa na odizolowanym porcie `11435`, nie kolidując z produkcyjnym botem tradingowym.
```bash
# Uruchomienie dedykowanego kontenera w tle
docker compose up -d

# Pobranie modeli programistycznych (qwen2.5-coder)
chmod +x pull-models.sh
./pull-models.sh