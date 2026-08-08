package cli

// Poprawki ścieżek z halucynacji modelu (7B: /home/user/…, Documents/…, repo=softai-dev).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// fixToolPathArgs — rewrite path/dir/repo w argumentach toola przed wykonaniem.
func fixToolPathArgs(name string, argsRaw json.RawMessage) json.RawMessage {
	args := coerceArgsMap(argsRaw)
	changed := false
	for _, key := range []string{"path", "dir"} {
		if v, ok := args[key]; ok {
			if fixed, ok2 := rewriteLocalPath(v); ok2 {
				args[key] = fixed
				changed = true
			}
		}
	}
	if name == "execute_git_command" {
		if repo := strings.TrimSpace(args["repo"]); repo != "" {
			if fixed, ok := rewriteGitRepo(repo); ok {
				args["repo"] = fixed
				changed = true
			}
		}
	}
	if !changed {
		return argsRaw
	}
	b, err := json.Marshal(args)
	if err != nil {
		return argsRaw
	}
	return json.RawMessage(b)
}

func rewriteLocalPath(path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return path, false
	}
	orig := path

	// Linux-halucynacja na macOS/Windows
	if strings.HasPrefix(path, "/home/user/") || path == "/home/user" {
		home, err := os.UserHomeDir()
		if err == nil {
			rest := strings.TrimPrefix(path, "/home/user")
			rest = strings.TrimPrefix(rest, "/")
			path = filepath.Join(home, rest)
		}
	}

	low := strings.ToLower(path)
	// Documents/pr/... albo documents/pr/...
	for _, pref := range []string{"documents/", "./documents/", "Documents/", "./Documents/"} {
		if strings.HasPrefix(path, pref) || strings.HasPrefix(low, strings.ToLower(pref)) {
			// zachowaj case-insensitive match
			rest := path
			for _, p := range []string{"./documents/", "documents/", "./Documents/", "Documents/"} {
				if len(rest) >= len(p) && strings.EqualFold(rest[:len(p)], p) {
					rest = rest[len(p):]
					break
				}
			}
			path = filepath.Join(DocumentsRoot, rest)
			break
		}
	}

	// sam "softai-dev" albo "./softai-dev" → WorkRoot jeśli pasuje
	base := filepath.Base(strings.TrimSuffix(path, "/"))
	if (path == "softai-dev" || path == "./softai-dev" || base == "softai-dev") && WorkRoot != "" {
		if filepath.Base(WorkRoot) == "softai-dev" {
			path = WorkRoot
		}
	}

	if path != orig {
		return path, true
	}
	// jeśli plik nie istnieje, a WorkRoot/path istnieje — spróbuj
	if !filepath.IsAbs(path) && WorkRoot != "" {
		if _, err := os.Stat(path); err != nil {
			cand := filepath.Join(WorkRoot, path)
			if _, err2 := os.Stat(cand); err2 == nil {
				return cand, true
			}
		}
	}
	_ = runtime.GOOS
	return path, path != orig
}

func rewriteGitRepo(repo string) (string, bool) {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return repo, false
	}
	// GitHub owner/name (np. przduchu/softai-dev) — nie ruszaj.
	if strings.Count(repo, "/") == 1 && !strings.HasPrefix(repo, "/") && !strings.HasPrefix(repo, ".") {
		a, b, _ := strings.Cut(repo, "/")
		if a != "" && b != "" && a != "pr" && a != "Documents" && a != "documents" {
			return repo, false
		}
	}
	if repo == "softai-dev" || repo == "./softai-dev" {
		if WorkRoot != "" {
			return WorkRoot, true
		}
	}
	return rewriteLocalPath(repo)
}

// WorkRootPromptBlock — twardy kontekst ścieżek do system promptu.
func WorkRootPromptBlock() string {
	if WorkRoot == "" {
		return ""
	}
	return "\n\n=== KATALOG ROBOCZY (WAŻNE) ===\n" +
		"Projekt softai-dev jest JUŻ w agent.work_root:\n" + WorkRoot + "\n" +
		"Documents: " + DocumentsRoot + "\n" +
		"Analiza projektu: list_directory z path=\"" + WorkRoot + "\" albo path=\".\" (gdy CWD=work_root).\n" +
		"NIE używaj /home/user/… (to nie ten OS). NIE szukaj softai-dev po całym dysku na start.\n" +
		"git: execute_git_command bez repo albo repo=\"" + WorkRoot + "\".\n"
}
