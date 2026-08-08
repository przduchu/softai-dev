package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveModelAlias(t *testing.T) {
	if ResolveModelAlias("7") != Model7B || ResolveModelAlias("14b") != Model14B {
		t.Fatal("alias")
	}
	if ResolveModelAlias("qwen2.5-coder:32b") != "qwen2.5-coder:32b" {
		t.Fatal("passthrough")
	}
}

func TestPersistAndStartupModel(t *testing.T) {
	root := t.TempDir()
	SoftAIHome = root
	if err := PersistModel(Model7B); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, activeModelFile))
	if string(b) != Model7B+"\n" {
		t.Fatalf("file: %q", b)
	}
	if ResolveStartupModel(Model14B) != Model7B {
		t.Fatal("persisted should win over config")
	}
	SoftAIHome = t.TempDir() // empty — brak active_model
	if ResolveStartupModel("") != Model7B {
		t.Fatal("default 7b")
	}
	if ResolveStartupModel("14") != Model14B {
		t.Fatal("config alias 14")
	}
}
