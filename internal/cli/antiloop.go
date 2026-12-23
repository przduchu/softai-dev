package cli

// Anti-loop: model 7B powtarza deep_scan / glob / code_search / save_memory aż do limitu rund.
// Blokujemy identyczne wywołania, zbędny deep_scan po find oraz flood save_memory (różne name).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MaxSaveMemoryPerTurn — anty-flood; przy większych analizach 5 faktów/turę wystarcza.
const MaxSaveMemoryPerTurn = 5

// MaxSearchHistoryPerTurn — 7B spamuje 8× prawie tą samą frazą i pali rundy.
const MaxSearchHistoryPerTurn = 3

func countToolInLog(namePrefix string, log []string) int {
	n := 0
	for _, s := range log {
		if strings.HasPrefix(s, namePrefix) {
			n++
		}
	}
	return n
}

func toolSignature(name string, argsRaw json.RawMessage) string {
	args := normalizeToolArgs(name, coerceArgsMap(argsRaw))
	// stabilny klucz — sort niepotrzebny przy małych mapach; kanoniczne pola
	switch name {
	case "find_nearby_directory", "deep_scan_directories":
		return name + "|phrase=" + strings.ToLower(strings.TrimSpace(args["search_phrase"])) +
			"|root=" + strings.ToLower(strings.TrimSpace(args["root"]))
	case "glob_files":
		return name + "|p=" + args["path"] + "|g=" + args["pattern"]
	case "code_search", "grep_content":
		return name + "|p=" + args["path"] + "|pat=" + args["pattern"] + "|g=" + args["glob"]
	case "list_directory", "read_file":
		return name + "|path=" + filepath.Clean(args["path"])
	case "save_memory", "recall_memory":
		return name + "|n=" + strings.ToLower(strings.TrimSpace(args["name"]))
	case "search_thread_history":
		return name + "|q=" + strings.ToLower(strings.TrimSpace(args["query"]))
	default:
		return name + "|" + string(argsRaw)
	}
}

// shouldSkipRepeatedTool — true = nie wykonuj. Log zawiera TYLKO udane wywołania (dopisuje caller).
func shouldSkipRepeatedTool(name string, argsRaw json.RawMessage, log []string) (skip bool, msg string, newLog []string) {
	sig := toolSignature(name, argsRaw)
	args := normalizeToolArgs(name, coerceArgsMap(argsRaw))
	newLog = log // nie dopisuj przed execute — Błąd nie może blokować retry

	// deep_scan zbędny, gdy find_nearby już szukał tej samej frazy(+root) w tej turze
	if name == "deep_scan_directories" {
		phrase := strings.ToLower(strings.TrimSpace(args["search_phrase"]))
		root := strings.ToLower(strings.TrimSpace(args["root"]))
		findSig := "find_nearby_directory|phrase=" + phrase + "|root=" + root
		deepPrefix := "deep_scan_directories|phrase=" + phrase + "|root=" + root
		for _, s := range log {
			if s == findSig || s == deepPrefix || strings.HasPrefix(s, deepPrefix) {
				msg = fmt.Sprintf(
					"Odmowa anti-loop: fraza %q (root=%q) już przeszukana (find/deep). NIE skanuj ponownie. "+
						"Weź ABSOLUTNĄ ścieżkę z wyniku, list_directory, potem read_file. Odpowiedz po POLSKU.",
					args["search_phrase"], args["root"])
				return true, msg, log
			}
		}
	}

	// limit globalny save_memory — różne name i tak spalają budżet rund
	if name == "save_memory" && countToolInLog("save_memory|", log) >= MaxSaveMemoryPerTurn {
		msg = fmt.Sprintf(
			"Odmowa: limit %d× save_memory na jedno zapytanie operatora. STOP zapisu pamięci. "+
				"Jeśli nie czytałeś README.md/CANON.md — read_file teraz (pełna ścieżka). Potem PODSUMUJ po POLSKU BEZ narzędzi.",
			MaxSaveMemoryPerTurn)
		return true, msg, log
	}
	if name == "search_thread_history" && countToolInLog("search_thread_history|", log) >= MaxSearchHistoryPerTurn {
		msg = fmt.Sprintf(
			"Odmowa: limit %d× search_thread_history na turę. Weź najlepsze trafienie z poprzednich wyników "+
				"albo jedna konkretna fraza z TREŚCI (np. \"Podsumowanie Systemu\", \"Redis\", \"Logowanie\") — nie parafrazuj pytania operatora.",
			MaxSearchHistoryPerTurn)
		return true, msg, log
	}

	for _, s := range log {
		if s == sig {
			if name == "save_memory" {
				msg = fmt.Sprintf(
					"Odmowa anti-loop: fakt %q już zapisany w tej turze. NIE wywołuj save_memory ponownie na ten name. "+
						"Kontynuuj analizę (list_directory/read_file) albo podsumuj po POLSKU.",
					args["name"])
				return true, msg, log
			}
			hint := "list_directory / read_file na INNEJ ścieżce"
			if WorkRoot != "" {
				hint = fmt.Sprintf("list_directory path=%q albo read_file path=%q", WorkRoot, filepath.Join(WorkRoot, "README.md"))
			}
			msg = fmt.Sprintf(
				"Odmowa anti-loop: narzędzie %s z tymi argumentami JUŻ się UDAŁO w tej turze. "+
					"Nie powtarzaj. Zrób INNY krok (%s) albo podsumuj WYŁĄCZNIE na podstawie wyników tool — bez wymyślania plików.",
				name, hint)
			return true, msg, log
		}
	}
	_ = sig
	return false, "", log
}

// toolCallSucceeded — wynik do anti-loop; Błąd/Odmowa nie blokują ponownej próby (np. po poprawie path).
func toolCallSucceeded(result string) bool {
	r := strings.TrimSpace(result)
	if r == "" {
		return false
	}
	if strings.HasPrefix(r, "Błąd") || strings.HasPrefix(r, "Odmowa") {
		return false
	}
	return true
}

// appendToolLog — dopisz sygnaturę po udanym execute.
func appendToolLog(log []string, name string, argsRaw json.RawMessage) []string {
	return append(log, toolSignature(name, argsRaw))
}

// looksLikeGlobPattern — code_search dostaje "*.go" zamiast treści do grepowania.
func looksLikeGlobPattern(pattern string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return false
	}
	if strings.HasPrefix(p, "*.") || strings.HasPrefix(p, "**/*") {
		return true
	}
	if strings.Contains(p, "*.") && !strings.Contains(p, " ") && len(p) < 40 {
		return true
	}
	return false
}

// resolveProjectPath — względne path (main.go) najpierw CWD, potem WorkRoot, potem cmd/softai-cli.
func resolveProjectPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return path
	}
	if fixed, ok := rewriteLocalPath(path); ok {
		path = fixed
	}
	if filepath.IsAbs(path) || isOperatorAbsPath(path) {
		return path
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if WorkRoot != "" {
		cand := filepath.Join(WorkRoot, path)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
		cand = filepath.Join(WorkRoot, "cmd", "softai-cli", path)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return path
}
