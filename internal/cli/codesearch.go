package cli

// C2 — code_search: ripgrep gdy dostępny, inaczej fallback grep_content.

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func codeSearch(root, pattern, globFilter string) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return "Błąd: puste pattern (szukasz TREŚCI w plikach, np. 'func RunSession' — nie '*.go')."
	}
	if looksLikeGlobPattern(pattern) {
		return fmt.Sprintf(
			"Błąd: %q to wzorzec NAZW plików, nie treść. Użyj glob_files z pattern=%q (albo list_directory). code_search służy do szukania w kodzie (np. 'AgentBrain', 'RequiresConfirmation').",
			pattern, pattern)
	}
	// Model czasem wkleja fragment poprzedniego wyniku toola jako pattern — odrzuć.
	if strings.Contains(pattern, "brak rg") || strings.Contains(pattern, "fallback grep") ||
		strings.Contains(pattern, "code_search:") {
		return "Błąd: pattern wygląda na komunikat błędu z poprzedniego toola, nie na zapytanie. Podaj konkretny fragment kodu/nazwę symbolu."
	}
	if root == "" {
		root = "."
	}
	if _, err := exec.LookPath("rg"); err == nil {
		return codeSearchRg(root, pattern, globFilter)
	}
	return grepContent(root, pattern, globFilter)
}

func codeSearchRg(root, pattern, globFilter string) string {
	args := []string{"--line-number", "--no-heading", "--color", "never", "--max-count", "5", "-m", "80"}
	if globFilter != "" {
		for _, g := range strings.Split(globFilter, ",") {
			g = strings.TrimSpace(g)
			if g != "" {
				args = append(args, "--glob", g)
			}
		}
	}
	args = append(args, "--", pattern, root)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "rg", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	if ctx.Err() == context.DeadlineExceeded {
		return out + "\n[TIMEOUT code_search 30s]"
	}
	// rg exit 1 = no matches
	if err != nil && out == "" {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
			return fmt.Sprintf("Brak trafień code_search /%s/ pod %s (rg).", pattern, root)
		}
		return fmt.Sprintf("rg błąd: %v\n%s", err, stderr.String())
	}
	lines := strings.Split(out, "\n")
	if len(lines) > 80 {
		lines = lines[:80]
		out = strings.Join(lines, "\n") + "\n… (obcięte do 80 linii)"
	}
	return fmt.Sprintf("code_search (rg) %d linii:\n%s", len(lines), out)
}
