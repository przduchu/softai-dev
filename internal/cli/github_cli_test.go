package cli

import (
	"encoding/json"
	"testing"
)

func TestValidRepo(t *testing.T) {
	if !validRepo("przduchu/softai-dev") {
		t.Fatal("expected valid")
	}
	if validRepo("softai-dev") || validRepo("a/b;rm") || validRepo("") {
		t.Fatal("expected invalid")
	}
	if validRepo("user/repo") || validRepo("owner/name") || validRepo("example/repo") {
		t.Fatal("placeholders must be invalid")
	}
}

func TestGitHubMutating(t *testing.T) {
	if !isGitHubMutating("pr_create") || !isGitHubMutating("pr_merge") {
		t.Fatal("mutating")
	}
	if isGitHubMutating("issues") {
		t.Fatal("read should not mutate")
	}
}

func TestRequiresConfirmationGitHubWrite(t *testing.T) {
	raw, _ := json.Marshal(map[string]string{
		"action": "pr_create", "repo": "przduchu/softai-dev", "title": "t",
	})
	must, _ := RequiresConfirmation(ModeAuto, "github_write", raw)
	if !must {
		t.Fatal("AUTO should confirm github_write")
	}
	must, _ = RequiresConfirmation(ModeTrusted, "github_write", raw)
	if !must {
		t.Fatal("TRUSTED should confirm github_write")
	}
	must, _ = RequiresConfirmation(ModeFull, "github_write", raw)
	if must {
		t.Fatal("FULL should not confirm")
	}
	// odczyt wolny w AUTO
	readRaw, _ := json.Marshal(map[string]string{"repo": "przduchu/softai-dev", "what": "issues"})
	must, _ = RequiresConfirmation(ModeAuto, "github_issues", readRaw)
	if must {
		t.Fatal("github_issues read should be free in AUTO")
	}
}
