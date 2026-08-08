package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchThreadHistoryFindsList(t *testing.T) {
	root := t.TempDir()
	SoftAIHome = root
	CurrentThreadID = "default"
	if err := InitSoftAI(root); err != nil {
		t.Fatal(err)
	}
	msgs := []Message{
		{Role: "user", Content: "zrób listę"},
		{Role: "assistant", Content: "### Podsumowanie\n1. Optymalizacja\n2. Redis\nlista zadań do zrobienia"},
		{Role: "user", Content: "coś innego"},
	}
	b, _ := json.Marshal(msgs)
	path := filepath.Join(threadDir("default"), threadHistoryFile)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	out := searchThreadHistory("lista zadań")
	if !strings.Contains(out, "Optymalizacja") && !strings.Contains(out, "lista zadań") {
		t.Fatalf("miss: %s", out)
	}
	miss := searchThreadHistory("xyz-nieistnieje-123")
	if !strings.Contains(miss, "Brak trafień") {
		t.Fatalf("want miss hint: %s", miss)
	}
}

func TestRecallMemoryList(t *testing.T) {
	root := t.TempDir()
	SoftAIHome = root
	CurrentThreadID = "default"
	_ = InitSoftAI(root)
	_ = saveMemory("fakt-a", "hook", "treść A")
	out := recallMemory("list")
	if !strings.Contains(out, "fakt-a") {
		t.Fatalf("list: %s", out)
	}
}
