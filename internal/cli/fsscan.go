package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func levenshteinDistance(s, t string) int {
	d := make([][]int, len(s)+1)
	for i := range d {
		d[i] = make([]int, len(t)+1)
	}
	for i := range d {
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for j := 1; j <= len(t); j++ {
		for i := 1; i <= len(s); i++ {
			if s[i-1] == t[j-1] {
				d[i][j] = d[i-1][j-1]
			} else {
				min := d[i-1][j] + 1
				if d[i][j-1]+1 < min {
					min = d[i][j-1] + 1
				}
				if d[i-1][j-1]+1 < min {
					min = d[i-1][j-1] + 1
				}
				d[i][j] = min
			}
		}
	}
	return d[len(s)][len(t)]
}

func scanNearbyCandidatesFast() []string {
	var candidates []string
	roots := []string{"..", "../.."}

	for _, root := range roots {
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		files, err := os.ReadDir(absRoot)
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() {
				name := f.Name()
				if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "venv" || name == ".venv" {
					continue
				}
				candidates = append(candidates, filepath.Join(absRoot, name))
			}
		}
	}
	return candidates
}

func scanNearbyCandidatesDeep() []string {
	var candidates []string
	startRoot, err := filepath.Abs("../../")
	if err != nil {
		startRoot = "."
	}

	_ = filepath.Walk(startRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			dirName := info.Name()
			if strings.HasPrefix(dirName, ".") ||
				dirName == "node_modules" ||
				dirName == "vendor" ||
				dirName == "target" ||
				dirName == "venv" ||
				dirName == ".venv" ||
				dirName == "__pycache__" ||
				dirName == ".git" ||
				dirName == ".idea" {
				return filepath.SkipDir
			}
			candidates = append(candidates, path)
		}
		return nil
	})
	return candidates
}

// pickFuzzyMatch — wybiera najlepszy katalog wg Levenshteina / substring.
// Przy braku sensownego dopasowania zwraca "" (NIE odległy miss — wcześniej zawsze zwracało bestMatch).
func pickFuzzyMatch(phrase string, candidates []string) (match string, dist int) {
	cleanPhrase := strings.ToLower(strings.TrimSpace(phrase))
	if cleanPhrase == "" || len(candidates) == 0 {
		return "", -1
	}

	// Substring (np. "trader" ⊂ "trader-core") — silniejsze niż odległy Levenshtein.
	for _, path := range candidates {
		baseName := strings.ToLower(filepath.Base(path))
		if baseName == cleanPhrase || strings.Contains(baseName, cleanPhrase) {
			return path, 0
		}
	}

	bestMatch := ""
	minDistance := 999
	for _, path := range candidates {
		baseName := strings.ToLower(filepath.Base(path))
		d := levenshteinDistance(cleanPhrase, baseName)
		if d < minDistance {
			minDistance = d
			bestMatch = path
		}
	}

	// [#33] Próg względny: dla krótkich fraz koszt 2 akceptował bzdury ('src'->'S2').
	maxDist := 1
	if len(cleanPhrase) >= 5 {
		maxDist = 2
	}
	if minDistance <= maxDist && bestMatch != "" {
		return bestMatch, minDistance
	}
	return "", -1
}

func fuzzyFindDirectories(brain *AgentBrain, phrase string, deep bool) []string {
	var candidates []string
	if deep {
		fmt.Println("⏳ \033[33m[Deep Scan Protocol]\033[0m Przeszukuję pełną strukturę dysku, to może chwilę potrwać...")
		candidates = scanNearbyCandidatesDeep()
	} else {
		candidates = scanNearbyCandidatesFast()
	}

	bestMatch, minDistance := pickFuzzyMatch(phrase, candidates)
	if bestMatch == "" {
		return nil
	}
	fmt.Printf("💡 \033[1;32m[Auto-Korekcja Levenshteina]\033[0m Mapowanie '%s' ➔ '%s' (Koszt: %d)\n", phrase, filepath.Base(bestMatch), minDistance)
	return []string{bestMatch}
}
