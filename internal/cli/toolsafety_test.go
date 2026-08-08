package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestFindCommandSafe(t *testing.T) {
	ok, _ := findCommandSafe([]string{"find", ".", "-name", "*.go"})
	if !ok {
		t.Fatal("plain find should be allowed")
	}
	ok, bad := findCommandSafe([]string{"find", ".", "-delete"})
	if ok || bad != "-delete" {
		t.Fatalf("expected block -delete, ok=%v bad=%q", ok, bad)
	}
	ok, bad = findCommandSafe([]string{"find", ".", "-exec", "rm", "{}", ";"})
	if ok || bad != "-exec" {
		t.Fatalf("expected block -exec, ok=%v bad=%q", ok, bad)
	}
}

func TestWithinWorkRoot(t *testing.T) {
	dir := t.TempDir()
	WorkRoot = dir
	inside := filepath.Join(dir, "a", "b.go")
	if !withinWorkRoot(inside) {
		t.Fatalf("expected inside: %s", inside)
	}
	outside := filepath.Join(os.TempDir(), "outside-softai-test")
	if withinWorkRoot(outside) {
		t.Fatalf("expected outside: %s", outside)
	}
}

func TestRequiresConfirmationGitAndWrite(t *testing.T) {
	dir := t.TempDir()
	WorkRoot = dir

	must, _ := RequiresConfirmation("execute_git_command", json.RawMessage(`{"subcommand":"status"}`))
	if must {
		t.Fatal("git status should not require confirm")
	}
	must, _ = RequiresConfirmation("execute_git_command", json.RawMessage(`{"subcommand":"push origin main"}`))
	if !must {
		t.Fatal("git push should require confirm")
	}

	outPath, _ := json.Marshal(map[string]string{"path": filepath.Join(os.TempDir(), "x.go"), "content": "x"})
	must, _ = RequiresConfirmation("write_file", outPath)
	if !must {
		t.Fatal("write outside WorkRoot should require confirm")
	}

	inPath, _ := json.Marshal(map[string]string{"path": filepath.Join(dir, "x.go"), "content": "x"})
	must, _ = RequiresConfirmation("write_file", inPath)
	if must {
		t.Fatal("write inside WorkRoot should not require confirm")
	}
}
