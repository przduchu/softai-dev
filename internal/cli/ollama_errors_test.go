package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestClassifyOllamaTransportError(t *testing.T) {
	cases := []struct {
		err     string
		wantSub string // fragment tytułu
		notSub  string // nie może sugerować tego
	}{
		{"net/http: timeout awaiting response headers", "model wolno startuje", "niedostępna"},
		{"dial tcp 192.168.1.25:11434: connect: connection refused", "niedostępna", "wolno startuje"},
		{"dial tcp: lookup ollama.local: no such host", "niedostępna", "wolno startuje"},
		{"Get \"http://x\": context deadline exceeded", "limit całego requestu", "connection refused"},
	}
	for _, tc := range cases {
		title, tip := classifyOllamaTransportError(errors.New(tc.err))
		if !strings.Contains(strings.ToLower(title), strings.ToLower(tc.wantSub)) {
			t.Fatalf("err=%q title=%q want substring %q", tc.err, title, tc.wantSub)
		}
		if tc.notSub != "" && strings.Contains(strings.ToLower(title), strings.ToLower(tc.notSub)) {
			t.Fatalf("err=%q title=%q must NOT contain %q", tc.err, title, tc.notSub)
		}
		if tip == "" {
			t.Fatalf("empty tip for %q", tc.err)
		}
	}
}

func TestFormatOllamaTransportErrorMentionsNotDown(t *testing.T) {
	err := formatOllamaTransportError(
		"http://192.168.1.25:11434/api/chat",
		"qwen2.5:7b",
		errors.New("net/http: timeout awaiting response headers"),
	)
	s := err.Error()
	if !strings.Contains(s, "NIE jest padnięty") && !strings.Contains(s, "działa") {
		t.Fatalf("operator musi wiedzieć, że serwer żyje: %s", s)
	}
	if strings.Contains(strings.ToLower(s), "connection refused") {
		t.Fatalf("fałszywy trop connection refused: %s", s)
	}
}
