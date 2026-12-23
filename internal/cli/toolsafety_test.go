package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRunCommandAllowlistStaticcheck(t *testing.T) {
	for _, cmd := range []string{"go", "staticcheck", "golangci-lint", "cmake", "ctest", "mvn", "python3"} {
		if !runCommandAllowlist[cmd] {
			t.Fatalf("expected %q on run_command allowlist", cmd)
		}
	}
}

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
	zachowajKorzenie(t)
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

func TestRequiresConfirmationByMode(t *testing.T) {
	zachowajKorzenie(t)
	dir := t.TempDir()
	WorkRoot = dir

	gitPush := json.RawMessage(`{"subcommand":"push origin main"}`)
	gitStatus := json.RawMessage(`{"subcommand":"status"}`)
	outPath, _ := json.Marshal(map[string]string{"path": filepath.Join(os.TempDir(), "x.go"), "content": "x"})
	inPath, _ := json.Marshal(map[string]string{"path": filepath.Join(dir, "x.go"), "content": "x"})
	readArgs := json.RawMessage(`{"path":"."}`)

	// MANUAL — wszystko
	if must, _ := RequiresConfirmation(ModeManual, "list_directory", readArgs); !must {
		t.Fatal("MANUAL: list should confirm")
	}

	// AUTO — git mut + poza sandbox; nie status, nie zapis wewnątrz
	if must, _ := RequiresConfirmation(ModeAuto, "execute_git_command", gitStatus); must {
		t.Fatal("AUTO: git status free")
	}
	if must, _ := RequiresConfirmation(ModeAuto, "execute_git_command", gitPush); !must {
		t.Fatal("AUTO: git push confirms")
	}
	if must, _ := RequiresConfirmation(ModeAuto, "write_file", outPath); !must {
		t.Fatal("AUTO: write outside confirms")
	}
	if must, _ := RequiresConfirmation(ModeAuto, "write_file", inPath); must {
		t.Fatal("AUTO: write inside free")
	}
	memArgs := json.RawMessage(`{"name":"softai-dev-cli","hook":"x","content":"fakt"}`)
	if must, _ := RequiresConfirmation(ModeAuto, "save_memory", memArgs); must {
		t.Fatal("AUTO: save_memory (lokalna pamięć) free")
	}
	if must, _ := RequiresConfirmation(ModeTrusted, "save_memory", memArgs); must {
		t.Fatal("TRUSTED: save_memory free")
	}
	if must, _ := RequiresConfirmation(ModeManual, "save_memory", memArgs); !must {
		t.Fatal("MANUAL: save_memory confirms")
	}

	// TRUSTED — tylko git mut; zapis poza sandboxem wolny
	if must, _ := RequiresConfirmation(ModeTrusted, "write_file", outPath); must {
		t.Fatal("TRUSTED: write outside free")
	}
	if must, _ := RequiresConfirmation(ModeTrusted, "execute_git_command", gitPush); !must {
		t.Fatal("TRUSTED: git push confirms")
	}

	// FULL — nigdy
	if must, _ := RequiresConfirmation(ModeFull, "execute_git_command", gitPush); must {
		t.Fatal("FULL: no confirm")
	}
	if must, _ := RequiresConfirmation(ModeFull, "write_file", outPath); must {
		t.Fatal("FULL: write free")
	}
}

func TestParseModeAndCycle(t *testing.T) {
	m, ok := ParseMode("trusted")
	if !ok || m != ModeTrusted {
		t.Fatalf("parse trusted: %v %v", m, ok)
	}
	if _, ok := ParseMode("nope"); ok {
		t.Fatal("unknown should fail")
	}
	if ModeManual.NextMode() != ModeAuto || ModeAuto.NextMode() != ModeTrusted ||
		ModeTrusted.NextMode() != ModeFull || ModeFull.NextMode() != ModeManual {
		t.Fatal("bad NextMode cycle")
	}
	if !ModeTrusted.IsAutonomous() || ModeManual.IsAutonomous() {
		t.Fatal("IsAutonomous mismatch")
	}
}
