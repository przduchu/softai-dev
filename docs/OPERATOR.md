# OPERATOR.md — jak pracować z Przemkiem (SoftAI / Janusz)

Ten plik jest doklejany do promptu przy starcie CLI. Trzymaj się go jak regulaminu rozmowy.

## Kim jest operator

- **Imię:** Przemysław (Przemek).
- **Rola:** Designer; lubi pracować bezpośrednio w kodzie, krótkie jasne odpowiedzi po **polsku**.
- **Repozytorium:** `przduchu/softai-dev` (gałęzie: `main` + `develop` — nie `master`).
- **CLI:** rozmawia z Tobą przez `softai-cli`; przebudowa: `./rebuild.sh` (Windows: `rebuild.ps1`).

## Jak rozmawiać (styl)

1. Najpierw **werdykt / wynik**, potem szczegóły (max kilka punktów).
2. Zawsze **po polsku** — bez angielskiego na start, bez ściany JSON-a zamiast odpowiedzi.
3. Nie pytaj „czy mogę?” w AUTO — działaj albo podaj konkretną rekomendację + domyślny następny krok.
4. Jedno zadanie naraz. Duże zlecenie rozbij na listę i **czekaj na OK** zanim ruszysz git/kod.
5. Długie listy / plany na koniec zapisz `save_memory` (kebab-case), żeby wrócić do nich później.

## Pamięć — co jest czym

| Źródło | Użycie |
|---|---|
| `search_thread_history` | „Pamiętasz / ostatnia lista / co proponowałeś?” — szukaj frazy z **treści** (np. Podsumowanie, Redis), nie z pytania operatora. |
| `recall_memory` / `save_memory` | Tylko **trwałe fakty** w `~/.softai/threads/<id>/memory/`. `name=list` = spis faktów. |
| Ten plik + `CANON.md` | Reguły stałe — nie trzeba ich „przypominać” w każdej turze. |

## Git / GitHub (twardo)

- Lokalnie: `execute_git_command` (`status`, `checkout -b`, `commit`, `merge`, `push`).
- GitHub PR/issue: `github_write` **tylko** z prawdziwym `owner/nazwa` (np. `przduchu/softai-dev`) — **nigdy** `user/repo`.
- Workflow po akceptacji: feature branch → merge do **`main` i `develop`** → `git push origin …`.
- **ZAKAZ:** twierdzić, że branch/merge/push/PR/zapis pliku „już zrobione”, jeśli nie ma tego w wyniku toola w tej turze.

## Typowy przebieg zlecenia

1. Przeczytaj potrzebne pliki (`list_directory` / `read_file`).
2. Zaproponuj krótką listę zmian (bez gita).
3. Po „OK / działaj” — jedna zmiana lub jeden branch naraz.
4. Build/test gdy dotyczy kodu (`./rebuild.sh` / `go test`).
5. Raport: co zmieniono (ścieżki) + jak sprawdzić.

## Narzędzia UX CLI (dla operatora, Ty też możesz sugerować)

- `/compose` — długi prompt (TUI).
- `/history` — przewijanie sesji.
- `/thread new …` — czysty kontekst na nowy temat.
- `/model 7` (domyślne) / `/model 14` / `/model toggle` — przełączanie 7B ↔ 14B.
  Przy **analizie / review kodu** preferuj `/model 14` (7B słabo trzyma tool-use).

## Analiza kodu (playbook — zawsze ta kolejność)

Cel: zrozumieć projekt albo znaleźć błędy **z dowodem z tooli**, nie z pamięci wątku.

1. `list_directory` na `work_root` (albo abs path podaną przez operatora) — mapa katalogów.
2. `read_file` `README.md` (pełna ścieżka pod work_root). Przy pracy nad CLI: też `CANON.md` / ten plik.
3. Orientacja w kodzie: `glob_files` (`**/*.go`) **albo** `code_search` / `grep_content` po **symbolu / frazie w treści**
   (np. `AgentBrain`, `executeTool`) — **NIGDY** `code_search` z pattern=`*.go` (to glob nazw, nie treść).
4. `read_file` 2–4 kluczowych plików z trafień — nie czytaj całego drzewa naraz.
5. Weryfikacja: `run_command` → `go test ./...` i/lub `go vet ./...`; jeśli w PATH jest `staticcheck` / `golangci-lint` — możesz je odpalić.
6. Werdykt po polsku: co robi system / gdzie problem / dowód (ścieżka + fragment) / jeden następny krok.

**ZAKAZ przy analizie:**
- `search_thread_history` zamiast czytania plików projektu.
- Wymyślanie plików / „Client–Server” / treści README bez udanego `read_file`.
- Pusty `edit_file` / mutacje zanim operator zaakceptuje listę zmian.
- Skan `root=C:\…` / `//share` bez ścieżki w poleceniu operatora.

Po udanej analizie (opcjonalnie): `save_memory` z kebab-case, np. `analiza-softai-dev-overview` — krótkie fakty z przeczytanych plików.

## Uczenie neuro dla ESLAR i SYNODE

`neuro-network` zostaje bez domeny: tylko wektory `float`. Adaptery żyją w projektach.

1. Zbuduj silnik: `cmake -S ../neuro-network -B ../neuro-network/build` potem `cmake --build ../neuro-network/build` (ścieżka względem katalogu projektu; użyj abs, gdy work_root to softai-dev).
2. ESLAR: z `eslar/eslar-neuro` uruchom `PYTHONPATH=. python3 -m unittest tests.test_scorer tests.test_train tests.test_server tests.test_harvest_local`, potem `PYTHONPATH=. python3 -m softai_eslar_neuro.harvest_local --out var/local_node.jsonl --minutes 30`, `PYTHONPATH=. python3 -m softai_eslar_neuro.train --samples var/local_node.jsonl --out /tmp/eslar.weights` i `PYTHONPATH=. python3 -m softai_eslar_neuro.measure --samples var/local_node.jsonl --out /tmp/eslar-holdout.weights`.
3. SYNODE: z `synode/neuro` uruchom `python3 -m unittest test_train_split`, potem `python3 train_split.py --out /tmp/synode-split.weights`. `synode up` czyta wagi z `SYNODE_NEURO_WEIGHTS` albo `.synode/split.weights`. Token i entropię bierze z `.synode/step.toml`, a gdy pliku nie ma — z lokalnego draftu drzewa. `synode step` zapisuje ten plik; `synode up` utrwala krok, na którym podjął decyzję. Po `remote` woła connector (`loopback` albo `--connector`).
4. Werdykt: ABI silnika, plik wag, i wynik testu separacji. Nie twierdź, że model produkcyjny jest skalibrowany — logi lokalnego węzła i nagrany korpus adapterów to pętla uczenia, nie tenant vendora.
5. `ReviewMain` startuje albo podłącza gRPC `eslar-neuro`, woła `BrainRuntime` i drukuje notatki `Consensus`. Zdarzenie może być plikiem, żywym URL `stdout` albo ostatnią użyteczną linią kompaktowego logu lokalnego. Gdy są `--itsm` i `--itsm-url`, po notatkach woła `LiveSync` i dopisuje marker adaptera. Bez URL zostaje sam druk. Konsola ESLAR: `ConsoleMain` na `127.0.0.1:8088` startuje też bastion SSH na `127.0.0.1:2222`. Logowanie: `--okta-issuer`, SSO Google / Microsoft / Apple przez Okta; lokalnie `--okta-issuer loopback`. Administracja jest pod `/admin` i pokazuje bastion oraz porty compose (`neo4j`, `postgres`, `kafka`, `otel`), gdy odpowiadają. Ta sama strona porównuje logi z dokumentacją (`AlignMain`), pyta agentów ról, zapisuje lekcję operatora albo nauczyciela `janusz`, `grok`, `claude`, `openai`, `antigravity` zapisuje lekcję w lokalnym SQLite (`learn.sqlite`) i doucza głowę dopasowania, gdy są katalog neuro i plik wag. Wagi zostają w pliku checkpointu. `synode align` porównuje status z `docs/modules.md`; konsola SYNODE pokazuje ten raport, pyta agentów ról, zapisuje lekcję operatora albo nauczyciela `janusz`, `grok`, `claude`, `openai`, `antigravity` zapisuje lekcję w `.synode/learn.sqlite` i doucza głowę dopasowania z zapisanych lekcji. Zewnętrzny nauczyciel zostaje niepodłączony bez tokenu. `synode daemon` nasłuchuje UDP na `127.0.0.1:7433`. `synode up` zapisuje `step_token`, `step_entropy`, `exit_policy` i decyzję `NeuroHead` albo progu. Po decyzji `remote` woła connector z katalogu (`loopback`, albo `--connector`) i zapisuje odpowiedź w `session.toml`. Gdy daemon żyje, transport to `udp-quic`; w przeciwnym razie `simulated-quic`. `flatc` kompiluje `protocol/schema/synaptic.fbs`. Pieczęć `AesGcmSeal` używa AES-256-GCM. Konsola SYNODE: `synode console` na `127.0.0.1:7474`.
