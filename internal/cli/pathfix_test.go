package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRewriteHomeUserAndDocuments(t *testing.T) {
	DocumentsRoot = "/Users/Duchu/Documents"
	WorkRoot = "/Users/Duchu/Documents/pr/softai-dev"
	home, _ := os.UserHomeDir()

	got, ok := rewriteLocalPath("/home/user/Documents/pr/softai-dev")
	want := filepath.Join(home, "Documents/pr/softai-dev")
	if !ok || got != want {
		t.Fatalf("home/user: got %q want %q ok=%v", got, want, ok)
	}
	got, ok = rewriteLocalPath("Documents/pr/softai-dev")
	if !ok || got != filepath.Join(DocumentsRoot, "pr/softai-dev") {
		t.Fatalf("Documents/: %q", got)
	}
	got, ok = rewriteGitRepo("softai-dev")
	if !ok || got != WorkRoot {
		t.Fatalf("git repo: %q", got)
	}
	if _, ok := rewriteGitRepo("przduchu/softai-dev"); ok {
		t.Fatal("github repo must not rewrite")
	}
}
