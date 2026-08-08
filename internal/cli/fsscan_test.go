package cli

import "testing"

func TestLevenshteinDistance(t *testing.T) {
	if d := levenshteinDistance("kitten", "sitting"); d != 3 {
		t.Fatalf("kitten/sitting: got %d want 3", d)
	}
	if d := levenshteinDistance("abc", "abc"); d != 0 {
		t.Fatalf("identical: got %d", d)
	}
}

func TestPickFuzzyMatch(t *testing.T) {
	cands := []string{
		"/Users/x/Documents/pr/trader-core",
		"/Users/x/Documents/pr/softai-dev",
		"/Users/x/Documents/pr/S2",
	}

	m, d := pickFuzzyMatch("softai-dev", cands)
	if m != "/Users/x/Documents/pr/softai-dev" || d != 0 {
		t.Fatalf("exact: got %q dist=%d", m, d)
	}

	m, d = pickFuzzyMatch("trader", cands)
	if m != "/Users/x/Documents/pr/trader-core" || d != 0 {
		t.Fatalf("substring: got %q dist=%d", m, d)
	}

	m, _ = pickFuzzyMatch("src", cands)
	if m != "" {
		t.Fatalf("distant miss should be empty, got %q", m)
	}

	m, _ = pickFuzzyMatch("zzzz-not-a-dir", cands)
	if m != "" {
		t.Fatalf("no match should be empty, got %q", m)
	}

	m, _ = pickFuzzyMatch("", cands)
	if m != "" {
		t.Fatalf("empty phrase should be empty")
	}
}
