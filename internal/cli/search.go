package cli

// [#14 CLI-parity] grep_content + glob_files — Janusz przestaje być „czytaczem wskazanych plików",
// sam ZNAJDUJE miejsce do zmiany. Czysty Go (bez zależności od rg); pomija katalogi śmieciowe i binarki.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxGrepMatches   = 200
	maxGlobResults   = 300
	maxGrepFileBytes = 2 * 1024 * 1024 // pliki większe pomijamy (logi/binarki)
)

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "target": true,
	"venv": true, ".venv": true, "__pycache__": true, ".idea": true, "dist": true,
}

func shouldSkipDir(name string) bool {
	return skipDirs[name] || (strings.HasPrefix(name, ".") && name != "." && name != "..")
}

// isBinary — heurystyka: NUL w pierwszych 8KB = binarka.
func isBinary(data []byte) bool {
	n := len(data)
	if n > 8192 {
		n = 8192
	}
	for i := 0; i < n; i++ {
		if data[i] == 0 {
			return true
		}
	}
	return false
}

// grepContent przeszukuje treść plików pod root regexem; opcjonalny globFilter (np. "*.go") po nazwie pliku.
func grepContent(root, pattern, globFilter string) string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Sprintf("Błąd: niepoprawny regex: %v", err)
	}
	if root == "" {
		root = "."
	}
	var out []string
	matches := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if shouldSkipDir(d.Name()) && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if matches >= maxGrepMatches {
			return filepath.SkipAll
		}
		if globFilter != "" {
			if ok, _ := filepath.Match(globFilter, d.Name()); !ok {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxGrepFileBytes {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || isBinary(data) {
			return nil
		}
		for i, line := range strings.Split(string(data), "\n") {
			if re.MatchString(line) {
				trimmed := strings.TrimSpace(line)
				if len(trimmed) > 200 {
					trimmed = trimmed[:200] + "…"
				}
				out = append(out, fmt.Sprintf("%s:%d: %s", path, i+1, trimmed))
				matches++
				if matches >= maxGrepMatches {
					break
				}
			}
		}
		return nil
	})
	if len(out) == 0 {
		return fmt.Sprintf("Brak trafień dla /%s/ pod %s (filtr: %q).", pattern, root, globFilter)
	}
	header := fmt.Sprintf("%d trafień (limit %d):\n", len(out), maxGrepMatches)
	return header + strings.Join(out, "\n")
}

// globFiles dopasowuje pliki wzorcem ze wsparciem ** (np. "**/*.go", "src/**/*.py"), sort po mtime malejąco.
func globFiles(root, pattern string) string {
	if root == "" {
		root = "."
	}
	// [#38] Nieistniejący root wcześniej dawał ciche "Brak plików" (pusto ≠ nie istnieje!) — model
	// wnioskował 'katalog nie ma plików .md' zamiast poprawić ścieżkę. Teraz: jasny błąd + rodzic.
	if _, err := os.Stat(root); err != nil {
		return fmt.Sprintf("Błąd: katalog %s nie istnieje.%s", root, parentHint(root))
	}
	// [#38] Model podaje kilka wzorców po przecinku ("**/*.md,**/*.go") — wspieramy alternatywą.
	var alts []string
	for _, p := range strings.Split(pattern, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		// tłumaczenie glob -> regex: ** = dowolna ścieżka, * = segment bez separatora, ? = znak
		reStr := regexp.QuoteMeta(p)
		reStr = strings.ReplaceAll(reStr, `\*\*/`, `(?:.*/)?`)
		reStr = strings.ReplaceAll(reStr, `\*\*`, `.*`)
		reStr = strings.ReplaceAll(reStr, `\*`, `[^/\\]*`)
		reStr = strings.ReplaceAll(reStr, `\?`, `.`)
		alts = append(alts, reStr)
	}
	if len(alts) == 0 {
		return "Błąd: pusty wzorzec."
	}
	re, err := regexp.Compile("^(?:" + strings.Join(alts, "|") + ")$")
	if err != nil {
		return fmt.Sprintf("Błąd: niepoprawny wzorzec: %v", err)
	}
	type hit struct {
		path  string
		mtime int64
	}
	var hits []hit
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if shouldSkipDir(d.Name()) && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if len(hits) >= maxGlobResults {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		if re.MatchString(rel) {
			info, _ := d.Info()
			var mt int64
			if info != nil {
				mt = info.ModTime().Unix()
			}
			hits = append(hits, hit{path: path, mtime: mt})
		}
		return nil
	})
	if len(hits) == 0 {
		return fmt.Sprintf("Brak plików pasujących do %q pod %s.", pattern, root)
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].mtime > hits[j].mtime })
	var out []string
	for _, h := range hits {
		out = append(out, h.path)
	}
	// [#32] Duży wynik zalewał kontekst 14B (realny przypadek: 300 ścieżek -> model „zapomniał" kim jest
	// i odpowiedział 'I don't have access'). Pokazujemy rozsądny ogon + instrukcję zawężenia.
	const maxShown = 60
	if len(out) > maxShown {
		return fmt.Sprintf("%d plików pasuje — POKAZUJĘ %d najnowszych (zawęź pattern albo path, np. konkretny podkatalog):\n%s",
			len(out), maxShown, strings.Join(out[:maxShown], "\n"))
	}
	return fmt.Sprintf("%d plików (najnowsze pierwsze):\n%s", len(out), strings.Join(out, "\n"))
}
