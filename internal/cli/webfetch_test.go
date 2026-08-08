package cli

import (
	"strings"
	"testing"
)

func TestSSRFBlockedURL(t *testing.T) {
	cases := []struct {
		url     string
		blocked bool
	}{
		{"http://localhost/admin", true},
		{"http://127.0.0.1:8080/", true},
		{"http://[::1]/", true},
		{"http://169.254.169.254/latest/meta-data/", true},
		{"http://0.0.0.0/", true},
		{"ftp://example.com/", true},
		{"not-a-url", true},
		{"https://example.com/path", false},
	}
	for _, tc := range cases {
		blocked, why := ssrfBlockedURL(tc.url)
		if blocked != tc.blocked {
			t.Errorf("%s: blocked=%v why=%q want blocked=%v", tc.url, blocked, why, tc.blocked)
		}
	}
}

func TestWebFetchSSRFRefuse(t *testing.T) {
	out := webFetch("http://127.0.0.1/")
	if !strings.HasPrefix(out, "Odmowa SSRF") {
		t.Fatalf("expected Odmowa SSRF, got %q", out)
	}
}
