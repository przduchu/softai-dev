package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// AgentTools — rejestr narzędzi (Adapter/ACL: abstrakcyjne JSON-intencje LLM -> wywołania systemowe).
var AgentTools = []Tool{
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "list_directory",
			Description: "Listuje zawartość wskazanego katalogu na dysku dewelopera.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"path": {Type: "string", Description: "Ścieżka do katalogu (np. '.' lub '../trader')."},
				},
				Required: []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "read_file",
			Description: "Czyta pełną zawartość wskazanego pliku tekstowego lub kodu źródłowego.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"path": {Type: "string", Description: "Ścieżka do pliku."},
				},
				Required: []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "find_nearby_directory",
			Description: "Szybkie LIKE (literówki OK). Bez root: work_root→documents→HOME→CWD. Parametr root (C:\\…, //share) TYLKO gdy operator podał tę ścieżkę w poleceniu — nie zgaduj dysków/share.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"search_phrase": {Type: "string", Description: "Fragment / podobna nazwa (np. 'trader', 'softa-dev' przy literówce)."},
					"root":          {Type: "string", Description: "Korzeń skanu poza HOME — wyłącznie ze ścieżki z polecenia operatora (C:\\\\…, //share)."},
				},
				Required: []string{"search_phrase"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "deep_scan_directories",
			Description: "Głębszy skan LIKE. Bez root: domyślne korzenie. Z root: tylko gdy operator wskazał abs/UNC. Gdy find_nearby nic nie dał.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"search_phrase": {Type: "string", Description: "Fragment / podobna nazwa katalogu lub pliku."},
					"root":          {Type: "string", Description: "Korzeń poza HOME — tylko ze ścieżki z polecenia operatora."},
				},
				Required: []string{"search_phrase"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "execute_git_command",
			Description: "Operacje git na repozytorium. Read-only (status/diff/log/show/branch) wykonują się od razu; mutacje (add/commit/push/pull) wymagają potwierdzenia operatora.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"subcommand": {Type: "string", Description: "Podpolecenie git (np. 'status' lub 'commit -m msg')."},
					"repo":       {Type: "string", Description: "Opcjonalna ścieżka repozytorium (git -C <repo>); domyślnie katalog bieżący."},
				},
				Required: []string{"subcommand"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "write_file",
			Description: "Zapisuje PEŁNĄ nową zawartość pliku (tworzy lub nadpisuje). Tylko wewnątrz katalogu roboczego.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"path":    {Type: "string", Description: "Ścieżka pliku do zapisania."},
					"content": {Type: "string", Description: "Pełna zawartość pliku."},
				},
				Required: []string{"path", "content"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "edit_file",
			Description: "Podmienia UNIKALNY fragment pliku: old_string -> new_string (old_string musi występować dokładnie raz).",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"path":       {Type: "string", Description: "Ścieżka edytowanego pliku."},
					"old_string": {Type: "string", Description: "Dokładny istniejący fragment (unikalny w pliku)."},
					"new_string": {Type: "string", Description: "Fragment zastępujący."},
				},
				Required: []string{"path", "old_string", "new_string"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "grep_content",
			Description: "Przeszukuje TREŚĆ plików regexem (jak grep -rn). Zwraca plik:linia + treść. Do znajdowania kodu/tekstu.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"pattern": {Type: "string", Description: "Wyrażenie regularne (Go syntax)."},
					"path":    {Type: "string", Description: "Katalog startowy (default '.')."},
					"glob":    {Type: "string", Description: "Opcjonalny filtr nazw plików (np. '*.go')."},
				},
				Required: []string{"pattern"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "glob_files",
			Description: "Znajduje PLIKI wzorcem ścieżki z ** (np. '**/*.go', 'src/**/*.py'). Najnowsze pierwsze.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"pattern": {Type: "string", Description: "Wzorzec glob (relatywny do path)."},
					"path":    {Type: "string", Description: "Katalog startowy (default '.')."},
				},
				Required: []string{"pattern"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "github_issues",
			Description: "ODCZYT GitHub przez gh CLI (macOS/Linux/Windows, wymaga gh auth login): issues/PRy, view, diff, checks, auth status.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"repo":  {Type: "string", Description: "owner/nazwa, np. przduchu/softai-dev (dla status/auth może być '-')."},
					"what":  {Type: "string", Description: "issues|prs|'issue N'|'pr N'|'pr_diff N'|'pr_checks N'|status"},
					"state": {Type: "string", Description: "open|closed|all (listy)."},
				},
				Required: []string{"repo"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "github_write",
			Description: "MUTACJE GitHub przez gh (Guard: potwierdzenie w AUTO/TRUSTED): pr_create, issue_create, comment, pr_merge. Wymaga gh auth login.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"action": {Type: "string", Description: "pr_create|issue_create|comment|pr_merge"},
					"repo":   {Type: "string", Description: "owner/nazwa"},
					"title":  {Type: "string", Description: "Tytuł (pr_create / issue_create)."},
					"body":   {Type: "string", Description: "Opis / treść komentarza."},
					"number": {Type: "string", Description: "Numer issue/PR (comment, pr_merge)."},
					"base":   {Type: "string", Description: "Branch bazowy PR (default main)."},
					"head":   {Type: "string", Description: "Branch źródłowy PR (opcjonalnie)."},
				},
				Required: []string{"action", "repo"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "save_memory",
			Description: "Zapamiętuje FAKT w pamięci AKTYWNEGO wątku (~/.softai/threads/<id>/memory). Przetrwa restart i /thread switch z powrotem.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"name":    {Type: "string", Description: "kebab-case identyfikator (np. 'trader-dev-team-sklad')."},
					"hook":    {Type: "string", Description: "Jedno zdanie do indeksu — po czym rozpoznać, że fakt jest potrzebny."},
					"content": {Type: "string", Description: "Pełna treść faktu (markdown)."},
				},
				Required: []string{"name", "hook", "content"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "recall_memory",
			Description: "Odczytuje FAKT z memory/ aktywnego wątku (nie historię czatu). name=list → lista faktów. Lista zadań z rozmowy → search_thread_history.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"name": {Type: "string", Description: "Slug faktu albo 'list'."},
				},
				Required: []string{"name"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "search_thread_history",
			Description: "Szuka w historii ROZMOWY aktywnego wątku (~/.softai/threads/<id>/history.json). Używaj gdy operator pyta 'pamiętasz ostatnią listę/zadania/propozycje' — to NIE jest recall_memory.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"query": {Type: "string", Description: "Fraza, np. 'lista zadań', 'podsumowanie', 'zmiany', 'propozycje'."},
				},
				Required: []string{"query"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "web_fetch",
			Description: "Pobiera stronę/API pod jawnym URL (http/https) i zwraca treść jako tekst (HTML odarty z tagów). Limit 256KB, timeout 20s.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"url": {Type: "string", Description: "Pełny URL, np. https://example.com/page"},
				},
				Required: []string{"url"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "run_command",
			Description: "Uruchamia polecenie z ALLOWLISTY (go, staticcheck, golangci-lint, cmake, ctest, mvn, python3|python, ls|dir, cat|type, grep/find/findstr, head, tail, wc, make, where|which) — bez shella. Git/GitHub: execute_git_command / github_*. find bez -exec/-delete.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"command": {Type: "string", Description: "Polecenie z argumentami (np. 'go test ./...')."},
					"dir":     {Type: "string", Description: "Opcjonalny katalog roboczy wykonania."},
				},
				Required: []string{"command"},
			},
		},
	},
}

// coerceArgsMap — JSON arguments → map[string]string (liczby/bool też jako string).
func coerceArgsMap(argsRaw json.RawMessage) map[string]string {
	out := map[string]string{}
	var generic map[string]interface{}
	if json.Unmarshal(argsRaw, &generic) != nil {
		var onlyStr map[string]string
		_ = json.Unmarshal(argsRaw, &onlyStr)
		return onlyStr
	}
	for k, v := range generic {
		switch t := v.(type) {
		case string:
			out[k] = t
		case float64:
			out[k] = fmt.Sprintf("%v", t)
		case bool:
			out[k] = fmt.Sprintf("%v", t)
		default:
			b, _ := json.Marshal(t)
			out[k] = string(b)
		}
	}
	return out
}

// normalizeToolArgs — aliasy kluczy, które model 7B/14B myli z kanonicznymi nazwami.
// Realny case: find_nearby_directory {"dir":"softai-dev"} zamiast search_phrase → puste szukanie.
func normalizeToolArgs(name string, args map[string]string) map[string]string {
	if args == nil {
		args = map[string]string{}
	}
	aliasFill := func(canonical string, alts ...string) {
		if strings.TrimSpace(args[canonical]) != "" {
			return
		}
		for _, a := range alts {
			if v := strings.TrimSpace(args[a]); v != "" {
				args[canonical] = v
				return
			}
		}
	}
	switch name {
	case "find_nearby_directory", "deep_scan_directories":
		// abs/UNC w dir/path → root (nie mylić z search_phrase)
		if strings.TrimSpace(args["root"]) == "" {
			for _, a := range []string{"under", "base", "dir", "directory", "path", "folder"} {
				if v := strings.TrimSpace(args[a]); v != "" && isOperatorAbsPath(v) {
					args["root"] = v
					break
				}
			}
		}
		aliasFill("search_phrase", "query", "phrase", "q", "name", "target")
		if strings.TrimSpace(args["search_phrase"]) == "" {
			for _, a := range []string{"dir", "directory", "folder", "path", "name"} {
				if v := strings.TrimSpace(args[a]); v != "" && !isOperatorAbsPath(v) {
					args["search_phrase"] = v
					break
				}
			}
		}
	case "list_directory", "read_file", "write_file", "edit_file", "grep_content", "glob_files":
		aliasFill("path", "dir", "directory", "folder", "file", "filepath", "filename")
	case "run_command":
		aliasFill("command", "cmd", "shell")
		aliasFill("dir", "cwd", "path", "directory")
	case "execute_git_command":
		aliasFill("subcommand", "command", "cmd", "args")
		aliasFill("repo", "path", "directory", "dir")
	case "web_fetch":
		aliasFill("url", "uri", "link", "href")
	case "save_memory":
		aliasFill("name", "key", "id", "title")
		aliasFill("content", "text", "body", "value")
		aliasFill("hook", "summary", "hint")
	case "recall_memory":
		aliasFill("name", "key", "id")
	case "search_thread_history":
		aliasFill("query", "q", "phrase", "search", "text", "pattern")
	case "github_issues":
		aliasFill("repo", "repository", "project")
		aliasFill("what", "query", "type")
	case "github_write":
		aliasFill("action", "op", "command", "what")
		aliasFill("repo", "repository", "project")
		aliasFill("title", "name", "subject")
		aliasFill("body", "text", "content", "message", "comment")
		aliasFill("number", "num", "id", "pr", "issue")
		aliasFill("base", "target", "into")
		aliasFill("head", "from", "source", "branch")
	case "web_search":
		aliasFill("query", "q", "search", "text", "phrase")
	case "code_search":
		aliasFill("pattern", "query", "q", "regex")
		aliasFill("path", "dir", "directory", "root")
		aliasFill("glob", "filter", "include")
	case "browser_snapshot", "browser_open":
		aliasFill("url", "uri", "link", "href")
	case "mcp_call":
		aliasFill("server", "mcp", "name")
		aliasFill("tool", "method", "fn")
		aliasFill("arguments_json", "arguments", "args", "params")
	}
	return args
}

// normalizeToolArgsJSON — jak normalizeToolArgs, ale na surowym JSON (przepisz arguments w ToolCall).
func normalizeToolArgsJSON(name string, argsRaw json.RawMessage) json.RawMessage {
	args := normalizeToolArgs(name, coerceArgsMap(argsRaw))
	b, err := json.Marshal(args)
	if err != nil {
		return argsRaw
	}
	return b
}

// executeTool — Adapter narzędzi. confirmed=true gdy operator już zatwierdził wywołanie
// (wtedy write/edit poza WorkRoot jest dozwolone — CANON §4 / Guard AUTO).
func executeTool(brain *AgentBrain, name string, argsRaw json.RawMessage, confirmed bool) string {
	args := normalizeToolArgs(name, coerceArgsMap(argsRaw))

	switch name {
	case "list_directory":
		path := resolveProjectPath(args["path"])
		args["path"] = path
		files, err := os.ReadDir(path)
		if err != nil {
			// [#29] Błędna ścieżka NIE może uczyć modelu "nie mam dostępu" — podpowiadamy sąsiadów
			// z katalogu nadrzędnego, żeby następny ruch był oczywisty.
			parent := filepath.Dir(strings.TrimRight(path, "/\\"))
			hint := ""
			if entries, e2 := os.ReadDir(parent); e2 == nil {
				var names []string
				for _, en := range entries {
					if en.IsDir() {
						names = append(names, en.Name())
					}
				}
				if len(names) > 0 {
					if len(names) > 25 {
						names = names[:25]
					}
					hint = fmt.Sprintf("\nKatalog nadrzędny %s zawiera: %s\nMasz dostęp — popraw ścieżkę i spróbuj ponownie.", parent, strings.Join(names, ", "))
				}
			}
			return fmt.Sprintf("Błąd ścieżki (katalog nie istnieje pod tą nazwą): %v%s", err, hint)
		}
		var result []string
		for _, f := range files {
			result = append(result, fmt.Sprintf("- %s (dir: %v)", f.Name(), f.IsDir()))
		}
		return strings.Join(result, "\n") + namesOnlyAnchor

	case "read_file":
		path := resolveProjectPath(args["path"])
		args["path"] = path
		// [#36] Model wymyśla ścieżki-pliki dla katalogów (np. 'trader-dev-team.md') i po błędzie
		// spada do deep-scanu całego dysku. Błąd ma prowadzić PROSTO do następnego ruchu.
		if st, serr := os.Stat(path); serr == nil && st.IsDir() {
			return fmt.Sprintf("Błąd: %s to KATALOG, nie plik. Użyj list_directory na nim, potem read_file na konkretnym pliku z listy.", path)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Sprintf("Błąd: %v%s", err, parentHint(path))
		}
		// [#2] Cap rozmiaru: jeden duży plik (log/binarka) nie może wysadzić okna kontekstu 14B.
		if len(content) > maxReadFileBytes {
			return fmt.Sprintf("%s\n\n[UWAGA: plik obcięty — pokazano %d z %d bajtów]",
				string(content[:maxReadFileBytes]), maxReadFileBytes, len(content))
		}
		return string(content)

	case "find_nearby_directory":
		phrase := strings.TrimSpace(args["search_phrase"])
		root := strings.TrimSpace(args["root"])
		if phrase == "" {
			return "Błąd: brak search_phrase. Przykład: {\"search_phrase\":\"bosa\",\"root\":\"C:\\\\bosaNol\"} albo bez root (domyślne korzenie)."
		}
		if root != "" && !operatorAuthorizedScanRoot(root, LastOperatorPrompt) {
			return fmt.Sprintf("Odmowa: root=%q poza HOME/work_root — skan tylko na polecenie operatora (musi wskazać tę ścieżkę/share w wiadomości). Bez root = domyślny skan lokalny.", root)
		}
		results := fuzzyFindDirectories(brain, phrase, false, root)
		if len(results) == 1 && strings.HasPrefix(results[0], "Błąd root:") {
			return results[0]
		}
		if len(results) == 0 {
			scope := "work_root→documents→HOME→CWD"
			if root != "" {
				scope = "root=" + root
			}
			return fmt.Sprintf("Nie znaleziono (szybki skan %s) dla: '%s'. Spróbuj deep_scan_directories (ten sam root) albo inną frazę.", scope, phrase)
		}
		return fmt.Sprintf("Dopasowania LIKE (katalogi+pliki):\n%s\n\n[STOP SKAN: NIE wywołuj deep_scan dla tej samej frazy+root. list_directory na trafieniu, potem read_file. Po polsku.]", strings.Join(results, "\n"))

	case "deep_scan_directories":
		phrase := strings.TrimSpace(args["search_phrase"])
		root := strings.TrimSpace(args["root"])
		if phrase == "" {
			return "Błąd: brak search_phrase. Przykład: {\"search_phrase\":\"…\",\"root\":\"//serwer/share\"}."
		}
		if root != "" && !operatorAuthorizedScanRoot(root, LastOperatorPrompt) {
			return fmt.Sprintf("Odmowa: root=%q poza HOME/work_root — deep_scan z root tylko gdy operator podał tę ścieżkę/share.", root)
		}
		results := fuzzyFindDirectories(brain, phrase, true, root)
		if len(results) == 1 && strings.HasPrefix(results[0], "Błąd root:") {
			return results[0]
		}
		if len(results) == 0 {
			return fmt.Sprintf("Głęboki skan LIKE nie zwrócił wyników dla: '%s' (root=%q)", phrase, root)
		}
		return fmt.Sprintf("Głęboki skan LIKE (katalogi+pliki):\n%s\n\n[STOP SKAN: dość szukania. list_directory + read_file (pełna ścieżka). Po polsku.]", strings.Join(results, "\n"))

	case "execute_git_command":
		fields := strings.Fields(args["subcommand"])
		// [#4] scoping: git -C <repo> zamiast zależności od CWD procesu
		gitArgs := fields
		if repo := strings.TrimSpace(args["repo"]); repo != "" {
			gitArgs = append([]string{"-C", repo}, fields...)
		}
		cmd := exec.Command("git", gitArgs...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		_ = cmd.Run()
		return fmt.Sprintf("STDOUT:\n%s\nSTDERR:\n%s", stdout.String(), stderr.String())

	case "write_file": // [#4]
		path := args["path"]
		if !withinWorkRoot(path) && !confirmed {
			return fmt.Sprintf("Odmowa: zapis poza katalogiem roboczym %s (wymaga potwierdzenia operatora).", WorkRoot)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Sprintf("Błąd: %v", err)
		}
		if err := os.WriteFile(path, []byte(args["content"]), 0o644); err != nil {
			return fmt.Sprintf("Błąd: %v", err)
		}
		return fmt.Sprintf("Zapisano %s (%d bajtów).", path, len(args["content"]))

	case "edit_file": // [#4]
		path := args["path"]
		if !withinWorkRoot(path) && !confirmed {
			return fmt.Sprintf("Odmowa: edycja poza katalogiem roboczym %s (wymaga potwierdzenia operatora).", WorkRoot)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Sprintf("Błąd: %v", err)
		}
		oldS, newS := args["old_string"], args["new_string"]
		if oldS == "" || oldS == newS {
			return "Błąd: old_string pusty lub identyczny z new_string."
		}
		if n := strings.Count(string(content), oldS); n != 1 {
			return fmt.Sprintf("Błąd: old_string występuje %d razy (wymagane dokładnie 1) — doprecyzuj fragment.", n)
		}
		updated := strings.Replace(string(content), oldS, newS, 1)
		if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
			return fmt.Sprintf("Błąd: %v", err)
		}
		return fmt.Sprintf("Zmieniono %s (1 podmiana).", path)

	case "grep_content": // [#14]
		return grepContent(args["path"], args["pattern"], args["glob"])

	case "glob_files": // [#14]
		return globFiles(args["path"], args["pattern"]) + namesOnlyAnchor

	case "github_issues": // odczyt przez gh (Win/Linux/macOS)
		return githubRead(args["repo"], args["what"], args["state"])

	case "github_write": // mutacje przez gh — Guard w toolsafety
		return githubWrite(args)

	case "web_search":
		return webSearch(args["query"])
	case "code_search":
		return codeSearch(args["path"], args["pattern"], args["glob"])
	case "browser_snapshot":
		return browserSnapshot(args["url"])
	case "browser_open":
		return browserOpen(args["url"])
	case "mcp_call":
		return mcpCall(args["server"], args["tool"], args["arguments_json"])

	case "save_memory": // [#12/F2]
		return saveMemory(args["name"], args["hook"], args["content"])

	case "recall_memory": // [#12/F2]
		return recallMemory(args["name"])

	case "search_thread_history":
		return searchThreadHistory(args["query"])

	case "web_fetch": // [#18]
		return webFetch(args["url"])

	case "run_command": // [#4] allowlista, bez shella, timeout
		fields := strings.Fields(args["command"])
		if len(fields) == 0 {
			return "Błąd: puste polecenie."
		}
		if !runCommandAllowlist[fields[0]] {
			return fmt.Sprintf("Odmowa: '%s' spoza allowlisty (go, staticcheck, golangci-lint, cmake, ctest, mvn, python3|python, ls|dir, cat|type, grep/find/findstr, head, tail, wc, make, where|which). Git→execute_git_command, GitHub→github_issues/github_write.", fields[0])
		}
		if fields[0] == "find" {
			if ok, bad := findCommandSafe(fields); !ok {
				return fmt.Sprintf("Odmowa: find z flagą '%s' zabronione (bezpiecznik: bez -exec/-delete/-ok).", bad)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, fields[0], fields[1:]...)
		if dir := strings.TrimSpace(args["dir"]); dir != "" {
			cmd.Dir = dir
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		out := fmt.Sprintf("STDOUT:\n%s\nSTDERR:\n%s", stdout.String(), stderr.String())
		if ctx.Err() == context.DeadlineExceeded {
			return out + "\n[TIMEOUT 120s]"
		}
		if err != nil {
			return out + fmt.Sprintf("\n[EXIT: %v]", err)
		}
		return out
	}
	// [#32] Nieznana nazwa — model często wkłada w 'name' NIE-narzędzie (np. nazwę pamięci).
	// Wynik ma UCZYĆ autokorekty: pełna lista + wskazówka na najczęstszą pomyłkę (save_memory).
	valid := make([]string, 0, len(AgentTools))
	for _, t := range AgentTools {
		valid = append(valid, t.Function.Name)
	}
	return fmt.Sprintf("Nieznane narzędzie '%s'. Dostępne: %s. Jeśli chciałeś ZAPISAĆ PAMIĘĆ — użyj save_memory z arguments {name, hook, content}.",
		name, strings.Join(valid, ", "))
}

// isKnownTool — [#32] walidacja nazwy przed wykonaniem fallback-wywołania.
func isKnownTool(name string) bool {
	for _, t := range AgentTools {
		if t.Function.Name == name {
			return true
		}
	}
	return false
}

// maxReadFileBytes — [#2] limit odczytu pliku (ochrona okna kontekstu modelu).
const maxReadFileBytes = 64 * 1024

// namesOnlyAnchor — [#36] kotwica anty-konfabulacyjna doklejana do wyników list/glob.
// Kanon §7 model 14B ignoruje (zmyślał TREŚĆ raportów po samym glob) — przypomnienie musi
// siedzieć w samym wyniku narzędzia, tuż przed generacją (wzorzec goal-anchora z #33).
const namesOnlyAnchor = "\n\n[UWAGA: powyżej są tylko NAZWY plików — NIE znasz ich TREŚCI. Zanim omówisz lub streścisz zawartość któregokolwiek, MUSISZ wywołać na nim read_file. Relacjonowanie treści bez odczytu = konfabulacja.]"

// parentHint — [#36] po nieudanym odczycie pokazuje zawartość katalogu nadrzędnego,
// żeby model poprawił ścieżkę zamiast uciekać w deep_scan całego dysku (wzorzec #29).
func parentHint(path string) string {
	parent := filepath.Dir(strings.TrimRight(path, "/\\"))
	entries, err := os.ReadDir(parent)
	if err != nil {
		return ""
	}
	var names []string
	for _, en := range entries {
		n := en.Name()
		if en.IsDir() {
			n += "/"
		}
		names = append(names, n)
	}
	if len(names) == 0 {
		return ""
	}
	if len(names) > 25 {
		names = names[:25]
	}
	return fmt.Sprintf("\nKatalog nadrzędny %s zawiera: %s\nMasz dostęp — popraw ścieżkę i spróbuj ponownie (katalogi kończą się na /).", parent, strings.Join(names, ", "))
}

// callFromObject — [#36] normalizacja jednego obiektu JSON do FunctionCall. Model 14B używa
// zamiennie "name"/"function_name"/"tool"/"tool_name" (i "arguments"/"args"/"parameters");
// realny przypadek: 8 bloków read_file z "function_name" = zero wykonań + konfabulacja.
func callFromObject(raw []byte) (FunctionCall, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return FunctionCall{}, false
	}
	// Styl OpenAI: {"function": {"name":..., "arguments":...}} — rozpakuj poziom niżej.
	if fn, ok := obj["function"]; ok && len(fn) > 0 && fn[0] == '{' {
		if c, ok2 := callFromObject(fn); ok2 {
			return c, true
		}
	}
	name := ""
	for _, k := range []string{"name", "function_name", "tool_name", "tool"} {
		if v, ok := obj[k]; ok {
			var s string
			if json.Unmarshal(v, &s) == nil && s != "" {
				name = s
				break
			}
		}
	}
	if name == "" {
		return FunctionCall{}, false
	}
	var argsRaw json.RawMessage
	for _, k := range []string{"arguments", "args", "parameters", "params"} {
		if v, ok := obj[k]; ok {
			argsRaw = v
			break
		}
	}
	return FunctionCall{Name: name, Arguments: argsRaw}, true
}

// parseFallbackTools — Facade/parser: wyłuskuje intencje narzędziowe z tekstu, gdy model nie użył
// natywnego tool_calls (markdown ```json, JSON w środku wypowiedzi, tablica wywołań).
// [#3] Tablica zwraca WSZYSTKIE wywołania (poprzednio po cichu ginęło wszystko poza pierwszym).
func parseFallbackTools(content string) ([]ToolCall, bool, string) {
	startObj := strings.Index(content, "{")
	startArray := strings.Index(content, "[")

	if startArray != -1 && (startObj == -1 || startArray < startObj) {
		endArray := strings.LastIndex(content, "]")
		if endArray > startArray {
			jsonCandidate := content[startArray : endArray+1]
			var listRaw []json.RawMessage
			if err := json.Unmarshal([]byte(jsonCandidate), &listRaw); err == nil && len(listRaw) > 0 {
				textBefore := strings.TrimSpace(content[:startArray])
				calls := make([]ToolCall, 0, len(listRaw))
				for i, raw := range listRaw {
					fc, ok := callFromObject(raw) // [#36] aliasy name/function_name także w tablicy
					if !ok {
						continue
					}
					calls = append(calls, ToolCall{ID: fmt.Sprintf("fallback_batch_%d", i), Type: "function", Function: fc})
				}
				if len(calls) > 0 {
					return calls, true, textBefore
				}
			}
		}
	}

	// [#35] WIELE bloków {...} w jednej odpowiedzi (model emituje po kilka ```json``` naraz).
	// Poprzednio: pierwsze '{' .. OSTATNIE '}' = tekst pomiędzy psuł JSON -> ZERO wykonań -> model
	// konfabulował wyniki nie-wykonanych wywołań. Teraz: dekodujemy KAŻDY poprawny obiekt po kolei.
	var calls []ToolCall
	firstStart := -1
	pos := 0
	for {
		idx := strings.Index(content[pos:], "{")
		if idx == -1 {
			break
		}
		start := pos + idx
		dec := json.NewDecoder(strings.NewReader(content[start:]))
		var probe json.RawMessage
		if err := dec.Decode(&probe); err == nil {
			consumed := []byte(content[start : start+int(dec.InputOffset())])
			if rawCall, ok := callFromObject(consumed); ok {
				// [#32] auto-naprawa malformacji save_memory: {"name":"<fakt>","hook":...,"content":...}
				if !isKnownTool(rawCall.Name) {
					var flat map[string]any
					if json.Unmarshal(consumed, &flat) == nil {
						if _, hasHook := flat["hook"]; hasHook {
							if _, hasContent := flat["content"]; hasContent {
								argsJSON, _ := json.Marshal(flat)
								rawCall = FunctionCall{Name: "save_memory", Arguments: json.RawMessage(argsJSON)}
							}
						}
					}
				}
				calls = append(calls, ToolCall{ID: fmt.Sprintf("fallback_%d", len(calls)), Type: "function", Function: rawCall})
				if firstStart == -1 {
					firstStart = start
				}
				pos = start + int(dec.InputOffset())
				continue
			}
		}
		pos = start + 1
	}
	// Filtr: przy wielu kandydatach wykonujemy tylko ZNANE narzędzia (JSON cytowany w prozie z polem
	// "name" nie może odpalać fantomów). Pojedynczy nieznany zostaje — executeTool zwróci lekcję (#32).
	if len(calls) > 1 {
		known := calls[:0]
		for _, c := range calls {
			if isKnownTool(c.Function.Name) {
				known = append(known, c)
			}
		}
		if len(known) > 0 {
			calls = known
		}
	}
	if len(calls) > 0 {
		textBeforeJson := strings.TrimSpace(content[:firstStart])
		textBeforeJson = strings.TrimSuffix(textBeforeJson, "```json")
		textBeforeJson = strings.TrimSuffix(textBeforeJson, "```")
		return calls, true, textBeforeJson
	}
	return nil, false, content
}
