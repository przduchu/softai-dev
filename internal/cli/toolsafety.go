package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// [#4] Polityka bezpieczeństwa narzędzi:
//   - WorkRoot: operacje ZAPISU na plikach tylko wewnątrz skonfigurowanego katalogu roboczego
//     (poza WorkRoot — wyłącznie po jawnym potwierdzeniu operatora),
//   - run_command: wyłącznie allowlista poleceń (bez wolnego shella); find bez -exec/-delete,
//   - git: read-only wolne; mutacje (commit/push/...) ZAWSZE za potwierdzeniem operatora — także w AUTO.

// WorkRoot — sandbox zapisu (config: agent.work_root). Odczyt zostaje szeroki (przeglądanie ../trader
// to core use-case); zapis poza WorkRoot wymaga potwierdzenia operatora.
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
	"go": true, "ls": true, "cat": true, "grep": true, "find": true,
	"head": true, "tail": true, "wc": true, "make": true,
}

// findDangerousFlags — find bez shella nadal może -exec/-delete; blokujemy te flagi.
var findDangerousFlags = map[string]bool{
	"-exec": true, "-execdir": true, "-ok": true, "-okdir": true,
	"-delete": true, "-f": true,
}

// gitReadOnly — podpolecenia git nie zmieniające stanu repo (wolne w AUTO).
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

// RequiresConfirmation — [#4] czy wywołanie wymaga potwierdzenia operatora NIEZALEŻNIE od trybu AUTO.
// Mutacje git (wszystko poza read-only) oraz zapisy plików poza WorkRoot nie przechodzą bez człowieka.
func RequiresConfirmation(name string, argsRaw json.RawMessage) (bool, string) {
	var args map[string]string
	_ = json.Unmarshal(argsRaw, &args)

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
	case "write_file", "edit_file":
		if !withinWorkRoot(args["path"]) {
			return true, fmt.Sprintf("zapis POZA katalogiem roboczym %s", WorkRoot)
		}
	}
	return false, ""
}
