package cli

// [#12/F2] Pamięć trwała FAKTÓW (wzorzec Claude'a): ~/.janusz/memory/ — jeden fakt = jeden plik .md,
// MEMORY.md = indeks (jedna linia na fakt) doklejany do promptu systemowego przy starcie.
// Osobne od sesji (#17): sesja = rozmowa, pamięć = wiedza przenoszona między rozmowami.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func memoryDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".janusz", "memory")
}

// LoadMemoryIndex zwraca zawartość MEMORY.md (indeks faktów) lub "" gdy brak.
func LoadMemoryIndex() string {
	data, err := os.ReadFile(filepath.Join(memoryDir(), "MEMORY.md"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

var reMemName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,60}$`)

// saveMemory zapisuje fakt (plik <name>.md) i dopisuje linię do indeksu MEMORY.md.
func saveMemory(name, hook, content string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if !reMemName.MatchString(name) {
		return "Błąd: name musi być kebab-case (a-z, 0-9, myślniki), 2-61 znaków."
	}
	if strings.TrimSpace(content) == "" {
		return "Błąd: pusta treść faktu."
	}
	dir := memoryDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Sprintf("Błąd: %v", err)
	}
	path := filepath.Join(dir, name+".md")
	_, existed := os.Stat(path)
	// [#32] dedup: identyczna treść -> no-op (model potrafi zapisać to samo 2× w pętli)
	if old, err := os.ReadFile(path); err == nil && string(old) == content {
		return fmt.Sprintf("Fakt '%s' już zapisany z IDENTYCZNĄ treścią — bez zmian. NIE zapisuj ponownie; przejdź do kolejnego kroku zadania.", name)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Sprintf("Błąd zapisu: %v", err)
	}
	// indeks: aktualizuj linię jeśli fakt istniał, inaczej dopisz
	idxPath := filepath.Join(dir, "MEMORY.md")
	line := fmt.Sprintf("- [%s](%s.md) — %s", name, name, strings.TrimSpace(hook))
	idx, _ := os.ReadFile(idxPath)
	var lines []string
	replaced := false
	for _, l := range strings.Split(string(idx), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if strings.Contains(l, "]("+name+".md)") {
			lines = append(lines, line)
			replaced = true
		} else {
			lines = append(lines, l)
		}
	}
	if !replaced {
		lines = append(lines, line)
	}
	if err := os.WriteFile(idxPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return fmt.Sprintf("Fakt zapisany, ale indeks nie: %v", err)
	}
	verb := "zapisany"
	if existed == nil {
		verb = "zaktualizowany"
	}
	return fmt.Sprintf("Fakt '%s' %s (%s). Indeks odświeżony — załaduje się przy następnym starcie; w tej sesji już go znasz z rozmowy.", name, verb, path)
}

// recallMemory czyta pełną treść zapamiętanego faktu.
func recallMemory(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if !reMemName.MatchString(name) {
		return "Błąd: niepoprawna nazwa faktu."
	}
	data, err := os.ReadFile(filepath.Join(memoryDir(), name+".md"))
	if err != nil {
		return fmt.Sprintf("Brak faktu '%s' (%v). Indeks dostępnych: patrz sekcja PAMIĘĆ w prompcie. To NIE jest błąd ani powód do zatrzymania — kontynuuj zadanie bez tej pamięci.", name, err)
	}
	return string(data)
}
