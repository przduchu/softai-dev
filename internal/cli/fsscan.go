package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Szybkie fuzzy-szukanie nazw (katalogi + pliki): najpierw $HOME / Documents / pr,
// potem CWD. Dopasowanie „like”: exact → substring → literówki (Levenshtein / okno).

const (
	fastMaxDepth   = 3
	deepMaxDepth   = 6
	fastMaxEntries = 8000
	deepMaxEntries = 40000
	maxResults     = 20
	scanBudgetFast = 250 * time.Millisecond
	scanBudgetDeep = 2 * time.Second
)

// katalogi pomijane w całości (prędkość + szum).
var skipScanDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "target": true,
	"venv": true, ".venv": true, "__pycache__": true, ".idea": true,
	"dist": true, "build": true, ".cache": true, "Library": true,
	"Applications": true, ".Trash": true, "Caches": true,
	"DerivedData": true, ".npm": true, ".cargo": true,
}

func levenshteinDistance(s, t string) int {
	if s == t {
		return 0
	}
	if len(s) == 0 {
		return len(t)
	}
	if len(t) == 0 {
		return len(s)
	}
	// dwa rzędy — O(min(n,m)) pamięci
	if len(s) > len(t) {
		s, t = t, s
	}
	prev := make([]int, len(s)+1)
	cur := make([]int, len(s)+1)
	for i := range prev {
		prev[i] = i
	}
	for j := 1; j <= len(t); j++ {
		cur[0] = j
		tj := t[j-1]
		for i := 1; i <= len(s); i++ {
			cost := 1
			if s[i-1] == tj {
				cost = 0
			}
			ins := cur[i-1] + 1
			del := prev[i] + 1
			sub := prev[i-1] + cost
			m := ins
			if del < m {
				m = del
			}
			if sub < m {
				m = sub
			}
			cur[i] = m
		}
		prev, cur = cur, prev
	}
	return prev[len(s)]
}

func normalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

func maxTypoDist(phraseLen int) int {
	switch {
	case phraseLen >= 8:
		return 3
	case phraseLen >= 5:
		return 2
	case phraseLen >= 3:
		return 1
	default:
		return 0 // bardzo krótkie: tylko exact/contains
	}
}

// likeScore — koszt dopasowania nazwy do frazy (niższy = lepszy). ok=false = brak sensu.
func likeScore(phrase, baseName string) (cost int, ok bool) {
	p := normalizeName(phrase)
	n := normalizeName(baseName)
	if p == "" || n == "" {
		return -1, false
	}
	if p == n {
		return 0, true
	}
	if strings.HasPrefix(n, p) {
		return 1, true
	}
	if strings.Contains(n, p) {
		return 2, true
	}

	maxD := maxTypoDist(len(p))
	if maxD == 0 {
		return -1, false
	}

	if d := levenshteinDistance(p, n); d <= maxD {
		return 10 + d, true
	}

	// Okno na dłuższej nazwie: „softa-dev” ≈ fragment „softai-dev”.
	if len(n) >= len(p)-maxD {
		best := maxD + 1
		for win := len(p) - maxD; win <= len(p)+maxD; win++ {
			if win < 2 || win > len(n) {
				continue
			}
			for i := 0; i+win <= len(n); i++ {
				d := levenshteinDistance(p, n[i:i+win])
				if d < best {
					best = d
					if best == 0 {
						return 3, true
					}
				}
			}
		}
		if best <= maxD {
			return 20 + best, true
		}
	}
	return -1, false
}

type scoredHit struct {
	path  string
	cost  int
	isDir bool
	phase int // niższy = wcześniejszy root (home first)
}

// pickFuzzyMatch — kompatybilność ze starymi testami: jeden najlepszy path z listy kandydatów.
func pickFuzzyMatch(phrase string, candidates []string) (match string, dist int) {
	best := ""
	bestCost := 1 << 30
	for _, path := range candidates {
		c, ok := likeScore(phrase, filepath.Base(path))
		if !ok || c >= bestCost {
			continue
		}
		bestCost = c
		best = path
	}
	if best == "" {
		return "", -1
	}
	return best, bestCost
}

func shouldSkipScanDir(name string) bool {
	if skipScanDirs[name] {
		return true
	}
	// ukryte (poza „.” / „..”) — szybciej i mniej szumu; .config rzadko to projekt
	if strings.HasPrefix(name, ".") && name != "." && name != ".." {
		return true
	}
	return false
}

type scanPhase struct {
	root  string
	depth int
}

// resolveScanRoot — root od operatora (abs/UNC/względny). Bez filepath.Abs na drive/UNC (psuje cross-OS).
func resolveScanRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", fmt.Errorf("pusty root")
	}
	if fixed, ok := rewriteLocalPath(root); ok {
		root = fixed
	}
	if !isOperatorAbsPath(root) {
		if abs, err := filepath.Abs(root); err == nil {
			root = abs
		}
	}
	st, err := os.Stat(root)
	if err != nil {
		return root, fmt.Errorf("root niedostępny: %w", err)
	}
	if !st.IsDir() {
		return root, fmt.Errorf("root nie jest katalogiem: %s", root)
	}
	return root, nil
}

func homeFirstRoots(deep bool, extraRoot string) []scanPhase {
	depthHome := 2
	depthDocs := fastMaxDepth
	depthWork := fastMaxDepth + 1
	if deep {
		depthHome = 3
		depthDocs = deepMaxDepth
		depthWork = deepMaxDepth + 1
	}

	// Gdy operator podał root (C:\…, //share, abs) — skan TYLKO tam (LIKE/literówki w tym drzewie).
	if strings.TrimSpace(extraRoot) != "" {
		if r, err := resolveScanRoot(extraRoot); err == nil {
			return []scanPhase{{r, depthWork + 1}}
		}
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}

	// Kolejność: work_root → rodzic → documents_root → home → CWD.
	var candidates []scanPhase
	if WorkRoot != "" {
		candidates = append(candidates, scanPhase{WorkRoot, depthWork})
		if parent := filepath.Dir(WorkRoot); parent != "" && parent != WorkRoot {
			candidates = append(candidates, scanPhase{parent, depthWork})
		}
	}
	if DocumentsRoot != "" {
		candidates = append(candidates, scanPhase{DocumentsRoot, depthDocs})
	}
	candidates = append(candidates,
		scanPhase{home, depthHome},
		scanPhase{".", depthDocs},
	)

	seen := map[string]bool{}
	var out []scanPhase
	for _, p := range candidates {
		if !isOperatorAbsPath(p.root) {
			if abs, e := filepath.Abs(p.root); e == nil {
				p.root = abs
			}
		}
		if seen[p.root] {
			continue
		}
		st, e := os.Stat(p.root)
		if e != nil || !st.IsDir() {
			continue
		}
		seen[p.root] = true
		out = append(out, p)
	}
	return out
}

func collectFuzzyHits(phrase string, deep bool, extraRoot string) []scoredHit {
	maxEntries := fastMaxEntries
	budget := scanBudgetFast
	if deep {
		maxEntries = deepMaxEntries
		budget = scanBudgetDeep
	}
	deadline := time.Now().Add(budget)
	entries := 0
	var hits []scoredHit

	home, _ := os.UserHomeDir()
	homeGo := ""
	if home != "" {
		homeGo = filepath.Join(home, "go")
	}

	phases := homeFirstRoots(deep, extraRoot)
	for pi, phase := range phases {
		if time.Now().After(deadline) || entries >= maxEntries {
			break
		}
		// Po dobrych trafieniach z wcześniejszych faz (home/pr) nie szukamy dalej, jeśli mamy dość.
		if pi > 0 && len(hits) >= 8 {
			sortHits(hits)
			if hits[0].cost <= 2 {
				break
			}
		}

		rootDepth := strings.Count(phase.root, string(os.PathSeparator))
		_ = filepath.WalkDir(phase.root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if time.Now().After(deadline) || entries >= maxEntries {
				return fs.SkipAll
			}
			name := d.Name()
			if d.IsDir() {
				if homeGo != "" && path == homeGo {
					return filepath.SkipDir // $HOME/go (mod cache) — ogromny
				}
				if path != phase.root && shouldSkipScanDir(name) {
					return filepath.SkipDir
				}
				depth := strings.Count(path, string(os.PathSeparator)) - rootDepth
				if path != phase.root && depth > phase.depth {
					return filepath.SkipDir
				}
			}
			if path == phase.root {
				return nil
			}
			entries++
			cost, ok := likeScore(phrase, name)
			if !ok {
				return nil
			}
			hits = append(hits, scoredHit{path: path, cost: cost, isDir: d.IsDir(), phase: pi})
			return nil
		})
	}
	return hits
}

func sortHits(hits []scoredHit) {
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].cost != hits[j].cost {
			return hits[i].cost < hits[j].cost
		}
		if hits[i].phase != hits[j].phase {
			return hits[i].phase < hits[j].phase
		}
		// katalogi przed plikami przy tym samym koszcie
		if hits[i].isDir != hits[j].isDir {
			return hits[i].isDir
		}
		return hits[i].path < hits[j].path
	})
}

func formatHits(hits []scoredHit) []string {
	if len(hits) == 0 {
		return nil
	}
	sortHits(hits)
	// dedup path
	seen := map[string]bool{}
	var lines []string
	for _, h := range hits {
		if seen[h.path] {
			continue
		}
		seen[h.path] = true
		kind := "file"
		if h.isDir {
			kind = "dir"
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s  (score=%d)", kind, h.path, h.cost))
		if len(lines) >= maxResults {
			break
		}
	}
	return lines
}

// fuzzyFindDirectories — katalogi+pliki LIKE; root="" → work_root/docs/HOME/CWD; root=abs/UNC → tylko to drzewo.
func fuzzyFindDirectories(brain *AgentBrain, phrase string, deep bool, root string) []string {
	_ = brain
	phrase = strings.TrimSpace(phrase)
	root = strings.TrimSpace(root)
	if phrase == "" {
		return nil
	}
	if root != "" {
		if _, err := resolveScanRoot(root); err != nil {
			return []string{fmt.Sprintf("Błąd root: %v", err)}
		}
		if deep {
			fmt.Printf("⏳ \033[33m[Deep Scan]\033[0m root=%s (katalogi+pliki, like/typo)…\n", root)
		} else {
			fmt.Printf("⏳ \033[33m[Find]\033[0m root=%s (katalogi+pliki, like/typo)…\n", root)
		}
	} else if deep {
		fmt.Println("⏳ \033[33m[Deep Scan]\033[0m work_root→documents→HOME→CWD (katalogi+pliki, like/typo)…")
	}
	hits := collectFuzzyHits(phrase, deep, root)
	lines := formatHits(hits)
	if len(lines) == 0 {
		return nil
	}
	best := hits
	sortHits(best)
	fmt.Printf("💡 \033[1;32m[Like-match]\033[0m '%s' → %d trafień (best: %s, score=%d)\n",
		phrase, len(lines), filepath.Base(best[0].path), best[0].cost)
	return lines
}
