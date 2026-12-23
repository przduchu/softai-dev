package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLevenshteinDistance(t *testing.T) {
	if d := levenshteinDistance("kitten", "sitting"); d != 3 {
		t.Fatalf("kitten/sitting: got %d want 3", d)
	}
	if d := levenshteinDistance("abc", "abc"); d != 0 {
		t.Fatalf("identical: got %d", d)
	}
}

func TestLikeScore(t *testing.T) {
	if c, ok := likeScore("softai-dev", "softai-dev"); !ok || c != 0 {
		t.Fatalf("exact: cost=%d ok=%v", c, ok)
	}
	if c, ok := likeScore("trader", "trader-core"); !ok || c > 2 {
		t.Fatalf("substring: cost=%d ok=%v", c, ok)
	}
	// literówka w środku / oknie
	if _, ok := likeScore("softa-dev", "softai-dev"); !ok {
		t.Fatal("typo window should match softa-dev ≈ softai-dev")
	}
	if _, ok := likeScore("src", "S2"); ok {
		t.Fatal("distant short miss should not match")
	}
	if _, ok := likeScore("zzzz-not-a-dir", "softai-dev"); ok {
		t.Fatal("no match")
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
	if m != "/Users/x/Documents/pr/trader-core" || d < 0 {
		t.Fatalf("substring: got %q dist=%d", m, d)
	}

	m, _ = pickFuzzyMatch("src", cands)
	if m != "" {
		t.Fatalf("distant miss should be empty, got %q", m)
	}

	m, _ = pickFuzzyMatch("", cands)
	if m != "" {
		t.Fatalf("empty phrase should be empty")
	}
}

func TestCollectFuzzyHitsHomeFirst(t *testing.T) {
	// Realny skan — szukamy siebie w Documents/pr (ten repo).
	//
	// Stan globalny ustawiamy SAMI: pusty `WorkRoot`/`DocumentsRoot` = ścieżka HOME-first, czyli
	// dokładnie to, co ten test bada. Inaczej wynik zależy od tego, jaką wartość zostawił poprzedni
	// test w pakiecie (patrz roots_isolation_test.go).
	zachowajKorzenie(t)
	WorkRoot, DocumentsRoot = "", ""

	hits := collectFuzzyHits("softai-dev", false, "")
	if len(hits) == 0 {
		// ⛔ ZERO TRAFIEŃ NIE JEST TU DOWODEM BŁĘDU. To skan PO REALNYM SYSTEMIE PLIKÓW z twardym
		// budżetem czasu: `deep=false` → `scanBudgetFast` = 250 ms na fazę (+ cap `maxEntries`).
		// Na obciążonej maszynie albo przy zimnym cache katalogów budżet wyczerpuje się, ZANIM skan
		// dojdzie do repo — i wtedy `t.Fatal` oskarżał kod o coś, czego nie zrobił.
		//
		// Zmierzone 2026-11-13 na macOS: ten test padł w pełnym przebiegu (5,72 s, zero trafień),
		// gdy ta sama maszyna liczyła inne baterie, a w izolacji przechodził w 0,06 s. Nie udało się
		// tego odtworzić na bezczynnej maszynie — czyli czerwień była ZALEŻNA OD OBCIĄŻENIA, nie od kodu.
		//
		// Dlatego: najpierw druga próba z większym budżetem (`deep=true` → 2 s), a dopiero brak
		// trafień TAM traktujemy jako „środowisko nie nadaje się do tego skanu" i pomijamy.
		hits = collectFuzzyHits("softai-dev", true, "")
	}
	if len(hits) == 0 {
		home, _ := os.UserHomeDir()
		pr := filepath.Join(home, "Documents", "pr")
		if _, err := os.Stat(pr); err != nil {
			t.Skip("brak ~/Documents/pr — pomijam integracyjny skan")
		}
		t.Skip("skan nie zmieścił się w budżecie (fast 250 ms + deep 2 s) — pomijam; to pomiar środowiska, nie kodu")
	}
	sortHits(hits)
	found := false
	for _, h := range hits {
		if strings.Contains(h.path, "softai-dev") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("brak softai-dev w wynikach: %+v", hits[:min(5, len(hits))])
	}
	// home-first: pierwsze trafienie nie powinno być głęboko poza Documents, jeśli jest lokalnie
	if hits[0].phase > 2 {
		t.Fatalf("best hit phase=%d (oczekiwano wczesnej fazy home/docs/pr)", hits[0].phase)
	}
}

func TestCollectFuzzyHitsUnderRoot(t *testing.T) {
	dir := t.TempDir()
	typoTarget := filepath.Join(dir, "bosaNol-core")
	if err := os.MkdirAll(typoTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o644)

	hits := collectFuzzyHits("bosanol", false, dir)
	if len(hits) == 0 {
		t.Fatal("oczekiwano LIKE pod root")
	}
	sortHits(hits)
	if !strings.Contains(strings.ToLower(hits[0].path), "bosanol") {
		t.Fatalf("best=%q", hits[0].path)
	}

	bad := collectFuzzyHits("bosanol", false, filepath.Join(dir, "nope"))
	if len(bad) != 0 {
		// resolve fail → puste fazy → brak hitów
		t.Fatalf("niedostępny root powinien dać 0 hitów, got %d", len(bad))
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
