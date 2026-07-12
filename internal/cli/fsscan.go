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

func fuzzyFindDirectories(brain *AgentBrain, phrase string, deep bool) []string {
	cleanPhrase := strings.ToLower(strings.TrimSpace(phrase))

	var candidates []string
	if deep {
		fmt.Println("⏳ \033[33m[Deep Scan Protocol]\033[0m Przeszukuję pełną strukturę dysku, to może chwilę potrwać...")
		candidates = scanNearbyCandidatesDeep()
	} else {
		candidates = scanNearbyCandidatesFast()
	}

	var bestMatch string
	minDistance := 999

	for _, path := range candidates {
		baseName := strings.ToLower(filepath.Base(path))
		dist := levenshteinDistance(cleanPhrase, baseName)
		if dist < minDistance {
			minDistance = dist
			bestMatch = path
		}
	}

	// [#33] Próg względny: dla krótkich fraz koszt 2 akceptował bzdury ('src'->'S2'). Dopasowanie
	// musi być bliskie PROPORCJONALNIE do długości frazy (>=5 znaków: do 2 edycji; krótsze: max 1).
	maxDist := 1
	if len(cleanPhrase) >= 5 {
		maxDist = 2
	}
	if minDistance <= maxDist && bestMatch != "" {
		fmt.Printf("💡 \033[1;32m[Auto-Korekcja Levenshteina]\033[0m Mapowanie '%s' ➔ '%s' (Koszt: %d)\n", phrase, filepath.Base(bestMatch), minDistance)
		return []string{bestMatch}
	}

	return []string{bestMatch}
}
