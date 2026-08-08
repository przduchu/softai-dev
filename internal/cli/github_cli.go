package cli

// Integracja GitHub przez oficjalne `gh` CLI (1A): działa na macOS / Linux / Windows
// po `gh auth login`. Odczyt wolny; mutacje (pr_create / issue_create / comment / pr_merge)
// idą przez Guard (2B) — jak mutacje git.

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// githubMutatingActions — wymagają potwierdzenia w AUTO/TRUSTED.
var githubMutatingActions = map[string]bool{
	"pr_create":    true,
	"issue_create": true,
	"comment":      true,
	"pr_merge":     true,
}

func isGitHubMutating(action string) bool {
	return githubMutatingActions[strings.ToLower(strings.TrimSpace(action))]
}

func lookPathGh() (string, error) {
	return exec.LookPath("gh")
}

func runGh(timeout time.Duration, args ...string) (string, error) {
	if _, err := lookPathGh(); err != nil {
		return "", fmt.Errorf("brak 'gh' w PATH — zainstaluj GitHub CLI i uruchom: gh auth login (%v)", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	errOut := strings.TrimSpace(stderr.String())
	if ctx.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("timeout %s", timeout)
	}
	if err != nil {
		if errOut != "" {
			return out, fmt.Errorf("%v: %s", err, errOut)
		}
		return out, err
	}
	if out == "" && errOut != "" {
		return errOut, nil
	}
	return out, nil
}

func validRepo(repo string) bool {
	repo = strings.TrimSpace(repo)
	if repo == "" || strings.ContainsAny(repo, " ;|&$`\n\r") {
		return false
	}
	parts := strings.Split(repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	// Placeholdery z halucynacji 7B (user/repo) — odrzuć zanim Guard zapyta operatora.
	low := strings.ToLower(repo)
	switch low {
	case "user/repo", "owner/repo", "owner/name", "org/repo", "your-org/your-repo",
		"username/repo", "example/repo", "null/null", "me/repo":
		return false
	}
	if parts[0] == "user" || parts[0] == "owner" || parts[0] == "example" || parts[0] == "null" {
		return false
	}
	return true
}

// githubRead — rozszerzony odczyt (tool github_issues / github).
// what: issues|prs|issue N|pr N|pr_diff N|pr_checks N|status
func githubRead(repo, what, state string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(what)))
	if len(fields) > 0 && (fields[0] == "status" || fields[0] == "auth") {
		out, err := runGh(20*time.Second, "auth", "status")
		if err != nil {
			return fmt.Sprintf("gh błąd: %v\n%s", err, out)
		}
		return out
	}
	if !validRepo(repo) {
		return "Błąd: repo w formie owner/nazwa (np. przduchu/softai-dev)."
	}
	if state == "" {
		state = "open"
	}
	var ghArgs []string
	switch {
	case len(fields) == 0 || fields[0] == "issues" || (fields[0] == "issue" && len(fields) == 1):
		ghArgs = []string{"issue", "list", "-R", repo, "--state", state, "--limit", "30"}
	case fields[0] == "prs" || (fields[0] == "pr" && len(fields) == 1):
		ghArgs = []string{"pr", "list", "-R", repo, "--state", state, "--limit", "30"}
	case fields[0] == "issue" && len(fields) > 1:
		ghArgs = []string{"issue", "view", fields[1], "-R", repo}
	case fields[0] == "pr" && len(fields) > 1:
		ghArgs = []string{"pr", "view", fields[1], "-R", repo}
	case fields[0] == "pr_diff" && len(fields) > 1:
		ghArgs = []string{"pr", "diff", fields[1], "-R", repo}
	case fields[0] == "pr_checks" && len(fields) > 1:
		ghArgs = []string{"pr", "checks", fields[1], "-R", repo}
	default:
		return "Błąd: what ∈ {issues, prs, 'issue <nr>', 'pr <nr>', 'pr_diff <nr>', 'pr_checks <nr>', status}."
	}
	out, err := runGh(45*time.Second, ghArgs...)
	if err != nil {
		return fmt.Sprintf("gh błąd: %v\n%s", err, out)
	}
	if strings.TrimSpace(out) == "" {
		return "Brak wyników (0 pozycji dla podanych kryteriów)."
	}
	return out
}

// githubWrite — mutacje (tool github_write). Guard w toolsafety.
// action: pr_create | issue_create | comment | pr_merge
func githubWrite(args map[string]string) string {
	action := strings.ToLower(strings.TrimSpace(args["action"]))
	repo := strings.TrimSpace(args["repo"])
	if action == "" {
		return "Błąd: action ∈ {pr_create, issue_create, comment, pr_merge}."
	}
	if !isGitHubMutating(action) {
		return fmt.Sprintf("Błąd: nieznane action '%s' (mutacje: pr_create, issue_create, comment, pr_merge).", action)
	}
	if !validRepo(repo) {
		return "Błąd: nieprawidłowe lub placeholderowe repo (np. user/repo). " +
			"Najpierw execute_git_command subcommand='remote -v' albo github_issues what=status; użyj prawdziwego owner/nazwa (np. przduchu/softai-dev). " +
			"Branch/merge/push lokalnie = execute_git_command, nie github_write pr_create."
	}

	title := strings.TrimSpace(args["title"])
	body := strings.TrimSpace(args["body"])
	number := strings.TrimSpace(args["number"])
	base := strings.TrimSpace(args["base"])
	head := strings.TrimSpace(args["head"])
	if base == "" {
		base = "main"
	}

	var ghArgs []string
	switch action {
	case "pr_create":
		if title == "" {
			return "Błąd: pr_create wymaga title (oraz zwykle body/head)."
		}
		ghArgs = []string{"pr", "create", "-R", repo, "--title", title, "--base", base}
		if body != "" {
			ghArgs = append(ghArgs, "--body", body)
		} else {
			ghArgs = append(ghArgs, "--body", "")
		}
		if head != "" {
			ghArgs = append(ghArgs, "--head", head)
		}
	case "issue_create":
		if title == "" {
			return "Błąd: issue_create wymaga title."
		}
		ghArgs = []string{"issue", "create", "-R", repo, "--title", title}
		if body != "" {
			ghArgs = append(ghArgs, "--body", body)
		}
	case "comment":
		if number == "" || body == "" {
			return "Błąd: comment wymaga number + body (komentarz do issue/PR)."
		}
		// gh issue comment działa też na PR (wspólny numer w GitHubie) — używamy issue comment.
		ghArgs = []string{"issue", "comment", number, "-R", repo, "--body", body}
	case "pr_merge":
		if number == "" {
			return "Błąd: pr_merge wymaga number."
		}
		ghArgs = []string{"pr", "merge", number, "-R", repo, "--merge"}
	}

	out, err := runGh(90*time.Second, ghArgs...)
	if err != nil {
		return fmt.Sprintf("gh błąd: %v\n%s", err, out)
	}
	if out == "" {
		return fmt.Sprintf("OK: %s na %s zakończone.", action, repo)
	}
	return out
}
