package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// [#4] Polityka bezpieczeństwa narzędzi:
//   - WorkRoot: sandbox zapisu; poza nim Guard zależy od poziomu autonomii,
//   - run_command: wyłącznie allowlista poleceń (bez wolnego shella); find bez -exec/-delete,
//   - git: read-only wolne; mutacje — Guard wg trybu (AUTO/TRUSTED pytają, FULL nie).

// WorkRoot — sandbox zapisu (config: agent.work_root). Odczyt zostaje szeroki (przeglądanie ../trader
// to core use-case); zapis poza WorkRoot zależy od trybu (AUTO pyta, TRUSTED/FULL nie).
var WorkRoot = DefaultWorkRoot()

// DocumentsRoot — baza do rewrite prefiksu documents/ (config: agent.documents_root).
var DocumentsRoot = DefaultDocumentsRoot()

// DefaultWorkRoot — przenośny default: $HOME/Documents/pr (nadpisywany configiem).
func DefaultWorkRoot() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Documents", "pr")
	}
	return "."
}

// DefaultDocumentsRoot — $HOME/Documents.
func DefaultDocumentsRoot() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Documents")
	}
	return "Documents"
}

// runCommandAllowlist — dozwolone pierwsze tokeny run_command (narzędzia build/inspekcja, bez mutacji systemu).
var runCommandAllowlist = map[string]bool{
	// uniksowe + Windows odpowiedniki (cross-OS).
	// git/gh NIE tu — idą przez execute_git_command / github_* (Guard mutacji).
	"go":            true,
	"staticcheck":   true,
	"golangci-lint": true,
	"cmake":         true,
	"ctest":         true,
	"mvn":           true,
	"python3":       true,
	"python":        true,
	"ls":            true, "dir": true, "cat": true, "type": true,
	"grep": true, "find": true, "findstr": true,
	"head": true, "tail": true, "wc": true, "make": true,
	"where": true, "which": true,
}

// findDangerousFlags — find bez shella nadal może -exec/-delete; blokujemy te flagi.
var findDangerousFlags = map[string]bool{
	"-exec": true, "-execdir": true, "-ok": true, "-okdir": true,
	"-delete": true, "-f": true,
}

// gitReadOnly — podpolecenia git nie zmieniające stanu repo (wolne w AUTO/TRUSTED).
var gitReadOnly = map[string]bool{
	"status": true, "diff": true, "log": true, "show": true, "branch": true,
	"remote": true, "blame": true, "shortlog": true, "describe": true,
}

func withinWorkRoot(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rootAbs, err := filepath.Abs(WorkRoot)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// findCommandSafe — true gdy find nie zawiera niebezpiecznych flag.
func findCommandSafe(fields []string) (bool, string) {
	for _, f := range fields[1:] {
		if findDangerousFlags[f] {
			return false, f
		}
	}
	return true, ""
}

// guardReason — surowy Guard (niezależny od trybu): mutacja git/github albo zapis poza WorkRoot.
func guardReason(name string, args map[string]string) (bool, string) {
	switch name {
	case "execute_git_command":
		fields := strings.Fields(args["subcommand"])
		if len(fields) == 0 {
			return false, ""
		}
		if gitReadOnly[fields[0]] {
			return false, ""
		}
		return true, fmt.Sprintf("git '%s' zmienia stan repozytorium", fields[0])
	case "github_write":
		action := strings.ToLower(strings.TrimSpace(args["action"]))
		if isGitHubMutating(action) {
			return true, fmt.Sprintf("github_write '%s' zmienia stan na GitHubie", action)
		}
		return true, "github_write wymaga potwierdzenia"
	case "write_file", "edit_file":
		if !withinWorkRoot(args["path"]) {
			return true, fmt.Sprintf("zapis POZA katalogiem roboczym %s", WorkRoot)
		}
	case "browser_open", "mcp_call":
		if must, reason := RegistryRequiresConfirm(name); must {
			return true, reason
		}
	}
	return false, ""
}

// RequiresConfirmation — czy wywołanie wymaga potwierdzenia przy danym poziomie autonomii.
//
//	MANUAL  — każde narzędzie
//	AUTO    — mutacje git/github + zapis poza WorkRoot (+ browser_open/mcp_call);
//	          save_memory (lokalne ~/.softai/threads/…) i zapis w WorkRoot — bez pytania
//	TRUSTED — mutacje git/github (+ browser_open/mcp_call); zapis poza sandboxem wolny
//	FULL    — nigdy
func RequiresConfirmation(mode ModeType, name string, argsRaw json.RawMessage) (bool, string) {
	if mode == ModeFull {
		return false, ""
	}
	if mode == ModeManual {
		return true, "tryb MANUAL — każde narzędzie wymaga potwierdzenia"
	}

	args := normalizeToolArgs(name, coerceArgsMap(argsRaw))
	must, reason := guardReason(name, args)
	if !must {
		if must2, reason2 := RegistryRequiresConfirm(name); must2 {
			return true, reason2
		}
		return false, ""
	}
	// TRUSTED: zapis poza WorkRoot przepuszczamy; git/github/mutate nadal Guard.
	if mode == ModeTrusted && (name == "write_file" || name == "edit_file") {
		return false, ""
	}
	return true, reason
}
