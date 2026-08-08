package tui

import (
	"strings"
	"testing"
)

func TestRenderHistoryContent(t *testing.T) {
	out := renderHistoryContent([]HistoryLine{
		{Role: "user", Content: "cześć żółć"},
		{Role: "assistant", Content: "ok"},
		{Role: "tool", Name: "read_file", Content: "dane"},
	})
	if !strings.Contains(out, "cześć żółć") {
		t.Fatalf("unicode missing: %s", out)
	}
	if !strings.Contains(out, "tool:read_file") {
		t.Fatalf("tool label: %s", out)
	}
}

func TestSoftAIRootForTUI(t *testing.T) {
	if SoftAIRootForTUI("/tmp/x") != "/tmp/x" {
		t.Fatal("custom root")
	}
}
