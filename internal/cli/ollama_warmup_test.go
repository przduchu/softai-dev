package cli

import (
	"testing"
	"time"
)

func TestProgressBarAndPhase(t *testing.T) {
	b := progressBar(0.5, 10)
	if b[0] != '[' || b[len(b)-1] != ']' {
		t.Fatalf("bar: %q", b)
	}
	if warmupPhase(0, "x") == "" {
		t.Fatal("phase empty")
	}
	if !containsASCII(warmupPhase(2*time.Minute, "qwen:14b"), "VRAM") {
		t.Fatalf("phase: %q", warmupPhase(2*time.Minute, "qwen:14b"))
	}
	if formatMMSS(125*time.Second) != "2:05" {
		t.Fatalf("mmss %q", formatMMSS(125*time.Second))
	}
}

func containsASCII(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(len(s) > 0 && stringIndexOf(s, sub) >= 0))
}

func stringIndexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
