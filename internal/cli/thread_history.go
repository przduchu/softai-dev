package cli

// search_thread_history — rozmowa w ~/.softai/threads/<id>/history.json (nie mylić z recall_memory/fakty).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	historySearchMaxHits    = 8
	historySearchSnippetRun = 700
)

// searchThreadHistory szuka frazy w historii aktywnego wątku (user/assistant/tool).
func searchThreadHistory(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "Błąd: puste query. Np. search_thread_history query=\"lista zadań\" albo \"podsumowanie\" / \"zmiany\"."
	}
	path := filepath.Join(threadDir(CurrentThreadID), threadHistoryFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("Brak history.json wątku %s (%v). Ścieżka: %s", CurrentThreadID, err, path)
	}
	var msgs []Message
	if err := json.Unmarshal(data, &msgs); err != nil {
		return fmt.Sprintf("Uszkodzony history.json: %v", err)
	}
	q := strings.ToLower(query)
	var hits []string
	// od najnowszych — operator pyta o „ostatnią” listę
	for i := len(msgs) - 1; i >= 0 && len(hits) < historySearchMaxHits; i-- {
		m := msgs[i]
		if m.Role == "system" {
			continue
		}
		body := m.Content
		if !strings.Contains(strings.ToLower(body), q) {
			continue
		}
		snip := clipRunes(body, historySearchSnippetRun)
		label := m.Role
		if m.Name != "" {
			label += ":" + m.Name
		}
		hits = append(hits, fmt.Sprintf("### trafienie %d (msg#%d %s)\n%s", len(hits)+1, i, label, snip))
	}
	if len(hits) == 0 {
		idx := LoadMemoryIndex()
		hint := "Brak trafień w historii rozmowy. Spróbuj innej frazy (lista, zadania, podsumowanie, zmiany).\n"
		if idx != "" {
			hint += "Fakty save_memory (osobna szuflada):\n" + idx + "\n"
		} else {
			hint += "Pamięć faktów (save_memory) jest pusta — lista mogła być tylko w czacie.\n"
		}
		hint += fmt.Sprintf("Plik: %s", path)
		return hint
	}
	return fmt.Sprintf(
		"Historia wątku %s — %d trafień dla %q (od najnowszych).\nPlik: %s\n\n%s\n\n[To jest ROZMOWA z history.json — nie myl z recall_memory. Ważne wnioski zapisz save_memory.]",
		CurrentThreadID, len(hits), query, path, strings.Join(hits, "\n\n"))
}

func clipRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}

// listMemoryFacts — indeks + nazwy plików .md w memory/.
func listMemoryFacts() string {
	dir := memoryDir()
	idx := LoadMemoryIndex()
	entries, err := os.ReadDir(dir)
	var names []string
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			n := e.Name()
			if n == "MEMORY.md" || !strings.HasSuffix(n, ".md") {
				continue
			}
			names = append(names, strings.TrimSuffix(n, ".md"))
		}
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Pamięć FAKTÓW wątku %s (%s):\n", CurrentThreadID, dir))
	if idx != "" {
		b.WriteString(idx + "\n")
	} else {
		b.WriteString("(pusty MEMORY.md)\n")
	}
	if len(names) > 0 {
		b.WriteString("Pliki: " + strings.Join(names, ", ") + "\n")
	}
	b.WriteString("Pełna treść: recall_memory name=<slug>.\n")
	b.WriteString("Historia rozmowy (listy zadań z czatu): search_thread_history query=…\n")
	return b.String()
}
