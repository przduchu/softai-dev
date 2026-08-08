package cli

import (
	"strings"
	"testing"
)

func TestThreadsCreateSwitchMemory(t *testing.T) {
	root := t.TempDir()
	SoftAIHome = root
	BaseSystemPrompt = "SYS"
	CurrentThreadID = "default"
	if err := InitSoftAI(root); err != nil {
		t.Fatal(err)
	}
	if CurrentThreadID != "default" {
		t.Fatalf("want default, got %s", CurrentThreadID)
	}

	id, err := CreateThread("analiza-softai", "Analiza softai-dev", true)
	if err != nil {
		t.Fatal(err)
	}
	if id != "analiza-softai" || CurrentThreadID != "analiza-softai" {
		t.Fatalf("switch on create: %s / %s", id, CurrentThreadID)
	}

	_ = saveMemory("projekt-cli", "softai-cli", "To jest CLI Janusza.")
	idx := LoadMemoryIndex()
	if !strings.Contains(idx, "projekt-cli") {
		t.Fatalf("index missing: %q", idx)
	}
	if recallMemory("projekt-cli") != "To jest CLI Janusza." {
		t.Fatal("recall mismatch")
	}

	brain := &AgentBrain{}
	hist := []Message{
		{Role: "system", Content: "old"},
		{Role: "user", Content: "czesc"},
	}
	SaveThreadHistory(hist)

	newH, err := SwitchThread(brain, hist, "default")
	if err != nil {
		t.Fatal(err)
	}
	if CurrentThreadID != "default" {
		t.Fatal("not on default")
	}
	if LoadMemoryIndex() != "" {
		t.Fatalf("default must not see other thread memory: %q", LoadMemoryIndex())
	}

	back, err := SwitchThread(brain, newH, "analiza-softai")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(LoadMemoryIndex(), "projekt-cli") {
		t.Fatal("memory should return with thread")
	}
	if len(back) < 2 {
		t.Fatalf("history should restore user msg, got %d", len(back))
	}
	if !strings.Contains(brain.SystemPrompt, "analiza-softai") {
		t.Fatalf("system prompt should mention thread: %s", brain.SystemPrompt)
	}
}

func TestInitSoftAIRestoresLastThread(t *testing.T) {
	root := t.TempDir()
	SoftAIHome = root
	BaseSystemPrompt = "SYS"
	if err := InitSoftAI(root); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateThread("ostatni", "Ostatni", true); err != nil {
		t.Fatal(err)
	}
	SaveThreadHistory([]Message{
		{Role: "system", Content: "x"},
		{Role: "user", Content: "kontynuuj"},
		{Role: "assistant", Content: "ok"},
	})

	CurrentThreadID = "default"
	SoftAIHome = root
	if err := InitSoftAI(root); err != nil {
		t.Fatal(err)
	}
	if CurrentThreadID != "ostatni" {
		t.Fatalf("want ostatni, got %s", CurrentThreadID)
	}
	resumed := ResumeActiveThreadHistory()
	if len(resumed) != 2 {
		t.Fatalf("want 2 msgs (bez system), got %d", len(resumed))
	}
}
