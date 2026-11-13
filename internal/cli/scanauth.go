package cli

// Autoryzacja skanu poza domyślnym zakresem (HOME / work_root / documents):
// root=C:\… lub //share tylko gdy operator wskazał to w bieżącym poleceniu.

import (
	"os"
	"path/filepath"
	"strings"
)

// LastOperatorPrompt — treść bieżącej turzy operatora (ustawiane w pętli agenta).
var LastOperatorPrompt string

func normalizePathMention(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, `\`, `/`)
	for strings.Contains(s, "//") && !strings.HasPrefix(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	return s
}

func pathUnderRoot(path, root string) bool {
	if root == "" || path == "" {
		return false
	}
	// Drive/UNC: nigdy filepath.Abs na obcym OS (c:\foo → CWD/c:\foo pod $HOME).
	if isOperatorAbsPath(path) && (reWinDriveAbs.MatchString(path) || reUNCAbs.MatchString(path)) {
		p := strings.TrimRight(normalizePathMention(path), "/")
		r := strings.TrimRight(normalizePathMention(root), "/")
		return p == r || strings.HasPrefix(p, r+"/")
	}
	pathAbs, err1 := filepath.Abs(path)
	rootAbs, err2 := filepath.Abs(root)
	if err1 != nil || err2 != nil {
		p := normalizePathMention(path)
		r := strings.TrimRight(normalizePathMention(root), "/")
		return p == r || strings.HasPrefix(p, r+"/")
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// scanRootInDefaultScope — root w work_root / documents / $HOME (domyślny nearby, bez specjalnego polecenia).
func scanRootInDefaultScope(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return true
	}
	// c:\… / //share — domyślny zakres TYLKO gdy work_root/docs to to samo drzewo (nie $HOME z Abs).
	foreign := reWinDriveAbs.MatchString(root) || reUNCAbs.MatchString(root)
	if foreign {
		if WorkRoot != "" && pathUnderRoot(root, WorkRoot) {
			return true
		}
		if DocumentsRoot != "" && pathUnderRoot(root, DocumentsRoot) {
			return true
		}
		return false
	}
	if WorkRoot != "" && pathUnderRoot(root, WorkRoot) {
		return true
	}
	if DocumentsRoot != "" && pathUnderRoot(root, DocumentsRoot) {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && pathUnderRoot(root, home) {
		return true
	}
	return false
}

func uncHostShare(root string) (host, share string) {
	n := normalizePathMention(root)
	if !strings.HasPrefix(n, "//") {
		return "", ""
	}
	rest := strings.TrimPrefix(n, "//")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" {
		return "", ""
	}
	host = parts[0]
	if len(parts) > 1 {
		share = parts[1]
	}
	return host, share
}

// operatorAuthorizedScanRoot — true gdy wolno skanować ten root w bieżącej turze.
func operatorAuthorizedScanRoot(root, prompt string) bool {
	root = strings.TrimSpace(root)
	if root == "" || scanRootInDefaultScope(root) {
		return true
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return false
	}
	p := normalizePathMention(prompt)
	r := strings.TrimRight(normalizePathMention(root), "/")
	if r != "" && strings.Contains(p, r) {
		return true
	}
	// warianty separatorów już w normalize; skróty: host UNC / pierwszy segment dysku
	if host, share := uncHostShare(root); host != "" {
		if strings.Contains(p, host) {
			if share == "" || strings.Contains(p, share) {
				return true
			}
			// „//asus-x” bez share w promptcie — host wystarczy przy UNC
			return true
		}
	}
	// C:\bossaNol → wspomniane "c:/bossanol" albo "c:\bossa" (prefiks nazwy)
	if reWinDriveAbs.MatchString(root) {
		rest := r
		if i := strings.Index(rest, ":/"); i >= 0 {
			rest = rest[i+2:]
		}
		rest = strings.Trim(rest, "/")
		first, _, _ := strings.Cut(rest, "/")
		if len(first) >= 3 && strings.Contains(p, first) {
			// wymaga śladu abs w promptcie (dysk lub //)
			if strings.Contains(p, ":/") || strings.Contains(p, ":\\") ||
				strings.Contains(prompt, `:\`) || strings.Contains(prompt, `:/`) ||
				strings.Contains(p, "//") {
				return true
			}
			// „na c:\bossa” — litera dysku + nazwa
			drive := strings.ToLower(string(root[0]))
			if strings.Contains(p, drive+":") && strings.Contains(p, first) {
				return true
			}
		}
	}
	return false
}
