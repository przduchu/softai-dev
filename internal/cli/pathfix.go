package cli

// Przenośne poprawki ścieżek z halucynacji modelu (obcy $HOME, względne Documents/,
// krótka nazwa = basename(WorkRoot)). Bez hardcodu nazwy projektu ani OS.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	reUnixForeignHome = regexp.MustCompile(`(?i)^/(?:home|Users)/[^/]+(?:/(.*))?$`)
	reWinForeignHome  = regexp.MustCompile(`(?i)^[a-z]:\\Users\\[^\\]+(?:\\(.*))?$`)
	// Absolutne z operatora: dysk Windows albo UNC/share — nigdy nie mapuj na $HOME/WorkRoot.
	reWinDriveAbs = regexp.MustCompile(`(?i)^[a-z]:[\\/]`)
	reUNCAbs      = regexp.MustCompile(`^(?://|\\\\)[^\\/]+`)
)

// isOperatorAbsPath — ścieżka podana „jak jest” (drive / UNC / unix abs), niezależnie od GOOS.
func isOperatorAbsPath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	if filepath.IsAbs(path) {
		return true
	}
	if reWinDriveAbs.MatchString(path) || reUNCAbs.MatchString(path) {
		return true
	}
	return false
}

// fixToolPathArgs — rewrite path/dir/repo w argumentach toola przed wykonaniem.
func fixToolPathArgs(name string, argsRaw json.RawMessage) json.RawMessage {
	args := coerceArgsMap(argsRaw)
	changed := false
	for _, key := range []string{"path", "dir", "root"} {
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

func workRootBase() string {
	if WorkRoot == "" {
		return ""
	}
	return filepath.Base(strings.TrimSuffix(WorkRoot, string(os.PathSeparator)))
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// remapForeignHome — /home/X/…, /Users/X/…, C:\Users\X\… → $HOME/… gdy oryginał nie istnieje.
func remapForeignHome(path string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path, false
	}
	homeAbs, err := filepath.Abs(home)
	if err == nil {
		home = homeAbs
	}

	var rest string
	if m := reUnixForeignHome.FindStringSubmatch(filepath.ToSlash(path)); m != nil {
		rest = m[1]
	} else if runtime.GOOS == "windows" || strings.Contains(path, `\`) {
		if m := reWinForeignHome.FindStringSubmatch(path); m != nil {
			rest = filepath.ToSlash(m[1])
		}
	}
	if rest == "" && !reUnixForeignHome.MatchString(filepath.ToSlash(path)) &&
		!reWinForeignHome.MatchString(path) {
		return path, false
	}

	cand := home
	if rest != "" {
		cand = filepath.Join(home, filepath.FromSlash(rest))
	}
	// Nie nadpisuj ścieżki, która już istnieje na tym OS (prawdziwy /Users/me/…).
	if pathExists(path) {
		return path, false
	}
	if cand == path {
		return path, false
	}
	return cand, true
}

func rewriteLocalPath(path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return path, false
	}
	orig := path

	// c:\…, \\server\share, //server/share, /unix/abs — zostaw (poza remapem obcego $HOME).
	operatorAbs := isOperatorAbsPath(path)

	if !operatorAbs || reUnixForeignHome.MatchString(filepath.ToSlash(path)) || reWinForeignHome.MatchString(path) {
		if fixed, ok := remapForeignHome(path); ok {
			path = fixed
			operatorAbs = isOperatorAbsPath(path)
		}
	}

	if !operatorAbs {
		// documents/... → agent.documents_root (config, przenośne)
		low := strings.ToLower(filepath.ToSlash(path))
		for _, pref := range []string{"./documents/", "documents/"} {
			if strings.HasPrefix(low, pref) {
				slash := filepath.ToSlash(path)
				rest := slash
				for _, p := range []string{"./documents/", "documents/", "./Documents/", "Documents/"} {
					if len(slash) >= len(p) && strings.EqualFold(slash[:len(p)], p) {
						rest = slash[len(p):]
						break
					}
				}
				path = filepath.Join(DocumentsRoot, filepath.FromSlash(rest))
				break
			}
		}

		// softai-dev albo softai-dev/README.md → work_root / work_root/README.md
		base := workRootBase()
		if base != "" && WorkRoot != "" {
			slash := filepath.ToSlash(path)
			slash = strings.TrimPrefix(slash, "./")
			if slash == base {
				path = WorkRoot
			} else if strings.HasPrefix(slash, base+"/") {
				path = filepath.Join(WorkRoot, filepath.FromSlash(strings.TrimPrefix(slash, base+"/")))
			} else {
				trimmed := strings.Trim(path, `/\`)
				pathBase := filepath.Base(strings.TrimSuffix(path, string(os.PathSeparator)))
				if path == "./"+base || pathBase == base || trimmed == base {
					path = WorkRoot
				}
			}
		}
	}

	if path != orig {
		return path, true
	}
	// względna ścieżka: jeśli nie ma w CWD, spróbuj pod WorkRoot
	if !operatorAbs && !filepath.IsAbs(path) && WorkRoot != "" && !pathExists(path) {
		cand := filepath.Join(WorkRoot, path)
		if pathExists(cand) {
			return cand, true
		}
	}
	return path, path != orig
}

func rewriteGitRepo(repo string) (string, bool) {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return repo, false
	}
	// GitHub owner/name — nie ruszaj (chyba że wygląda jak lokalny względny katalog).
	if strings.Count(repo, "/") == 1 && !strings.HasPrefix(repo, "/") && !strings.HasPrefix(repo, ".") {
		a, b, _ := strings.Cut(repo, "/")
		// typowe lokalne prefiksy z Documents — nie mylić z github
		if a != "" && b != "" && !strings.EqualFold(a, "pr") && !strings.EqualFold(a, "documents") {
			return repo, false
		}
	}
	base := workRootBase()
	if base != "" && (repo == base || repo == "./"+base) && WorkRoot != "" {
		return WorkRoot, true
	}
	return rewriteLocalPath(repo)
}

// WorkRootPromptBlock — przenośny kontekst ścieżek (bez nazwy projektu na sztywno).
func WorkRootPromptBlock() string {
	if WorkRoot == "" {
		return ""
	}
	base := workRootBase()
	var b strings.Builder
	b.WriteString("\n\n=== KATALOG ROBOCZY (WAŻNE) ===\n")
	b.WriteString("agent.work_root (sandbox + domyślny projekt):\n")
	b.WriteString(WorkRoot)
	b.WriteByte('\n')
	if DocumentsRoot != "" {
		b.WriteString("agent.documents_root: ")
		b.WriteString(DocumentsRoot)
		b.WriteByte('\n')
	}
	b.WriteString("Analiza BIEŻĄCEGO projektu: list_directory path=\".\" albo path=\"")
	b.WriteString(WorkRoot)
	b.WriteString("\".\n")
	if base != "" {
		b.WriteString("git lokalnie: execute_git_command bez repo albo repo=\"")
		b.WriteString(WorkRoot)
		b.WriteString("\" (nie repo=\"")
		b.WriteString(base)
		b.WriteString("\" jako samą nazwę, jeśli nie jesteś w CWD).\n")
	}
	b.WriteString("NIE zgaduj $HOME innego OS (/home/user, C:\\Users\\…). Używaj ścieżek z work_root / wyników narzędzi.\n")
	b.WriteString("Ścieżka ABSOLUTNA od operatora: użyj DOKŁADNIE w list/read/write.\n")
	b.WriteString("Skan LIKE: domyślnie TYLKO work_root/documents/HOME (bez root). root=C:\\… lub //share WYŁĄCZNIE gdy operator w TEJ wiadomości kazał szukać tam (np. „znajdź na c:\\bossa”). NIE zgaduj dysków/share.\n")
	b.WriteString("Inny katalog bez ścieżki od operatora: find_nearby bez root. deep_scan tylko gdy find nic nie dał.\n")
	return b.String()
}
