package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteForeignHomeAndWorkRootBase(t *testing.T) {
	zachowajKorzenie(t)
	dir := t.TempDir()
	proj := filepath.Join(dir, "my-project")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	DocumentsRoot = filepath.Join(dir, "Documents")
	if err := os.MkdirAll(DocumentsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	WorkRoot = proj
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	got, ok := rewriteLocalPath("/home/user/Documents/pr/x")
	want := filepath.Join(home, "Documents/pr/x")
	if !ok || got != want {
		t.Fatalf("foreign unix home: got %q want %q ok=%v", got, want, ok)
	}

	got, ok = rewriteLocalPath("Documents/foo")
	if !ok || got != filepath.Join(DocumentsRoot, "foo") {
		t.Fatalf("documents/: %q", got)
	}

	got, ok = rewriteGitRepo("my-project")
	if !ok || got != WorkRoot {
		t.Fatalf("git short name: %q ok=%v", got, ok)
	}
	if _, ok := rewriteGitRepo("owner/my-project"); ok {
		t.Fatal("github owner/name must not rewrite")
	}
}

func TestWorkRootPromptMentionsFindNearby(t *testing.T) {
	zachowajKorzenie(t)
	WorkRoot = "/tmp/proj"
	DocumentsRoot = "/tmp/docs"
	s := WorkRootPromptBlock()
	for _, part := range []string{"find_nearby", "work_root", WorkRoot, "NIE zgaduj"} {
		if !strings.Contains(s, part) {
			t.Fatalf("prompt missing %q in %q", part, s)
		}
	}
}

func TestOperatorAbsPathsUntouched(t *testing.T) {
	zachowajKorzenie(t)
	WorkRoot = "/tmp/proj-work"
	DocumentsRoot = "/tmp/docs"
	for _, p := range []string{
		`c:\bosaNol`,
		`C:/bosaNol/sub`,
		`\\asys-duchu\share`,
		`//asys-duchu/share`,
	} {
		got, ok := rewriteLocalPath(p)
		if ok || got != p {
			t.Fatalf("must keep operator abs %q → got %q ok=%v", p, got, ok)
		}
		if !isOperatorAbsPath(p) {
			t.Fatalf("isOperatorAbsPath(%q)=false", p)
		}
	}
}
