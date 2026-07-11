package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// [#4] Polityka bezpieczeństwa narzędzi:
//   - WorkRoot: operacje ZAPISU na plikach tylko wewnątrz skonfigurowanego katalogu roboczego,
//   - run_command: wyłącznie allowlista poleceń (bez wolnego shella),
//   - git: read-only wolne; mutacje (commit/push/...) ZAWSZE za potwierdzeniem operatora — także w AUTO.

// WorkRoot — sandbox zapisu (config: agent.work_root). Odczyt zostaje szeroki (przeglądanie ../trader
// to core use-case); zapis poza WorkRoot jest odrzucany.
var WorkRoot = "/mnt/c/Users/przem/Documents/pr"

// runCommandAllowlist — dozwolone pierwsze tokeny run_command (narzędzia build/inspekcja, bez mutacji systemu).
var runCommandAllowlist = map[string]bool{
	"go": true, "ls": true, "cat": true, "grep": true, "find": true,
	"head": true, "tail": true, "wc": true, "make": true,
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
