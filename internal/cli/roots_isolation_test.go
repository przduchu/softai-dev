package cli

import "testing"

// zachowajKorzenie — przywraca globalne WorkRoot/DocumentsRoot po zakończeniu testu.
//
// `WorkRoot` i `DocumentsRoot` to zmienne PAKIETU, a testy Go w jednym pakiecie dzielą proces.
// Siedem testów w czterech plikach przypisywało je i nie cofało — m.in. `TestRewriteProjectRelativeFile`
// ustawia `WorkRoot = "/Users/x/Documents/pr/softai-dev"`, czyli ścieżkę, która NIE ISTNIEJE (dla tego
// testu to bez znaczenia, bo sprawdza samo przepisanie napisu). Wartość zostaje jednak ustawiona dla
// WSZYSTKICH kolejnych testów w tym pakiecie.
//
// ⚠️ UCZCIWE ZASTRZEŻENIE: ten helper to HIGIENA, a NIE udowodniona przyczyna żadnej obserwowanej
// czerwieni. Sprawdziłem to mutacją — po zdjęciu zarówno tego restore'u, jak i własnego ustawienia
// korzeni w `TestCollectFuzzyHitsHomeFirst`, pełny przebieg pakietu nadal jest ZIELONY. Gdybym zostawił
// komentarz „to naprawia test X", byłby to opis, którego pomiar nie potwierdza.
//
// Powód, dla którego to jednak zostaje: wyciek stanu między testami jest faktem, a nie hipotezą
// (kontrola pozytywna niżej), i każdy nowy test czytający `WorkRoot` dziedziczy dziś wartość po
// losowym poprzedniku — to jest dokładnie ten rodzaj zależności od KOLEJNOŚCI, który daje czerwień
// nie do odtworzenia w izolacji.
func zachowajKorzenie(t *testing.T) {
	t.Helper()
	wr, dr := WorkRoot, DocumentsRoot
	t.Cleanup(func() {
		WorkRoot, DocumentsRoot = wr, dr
	})
}

// TestIzolacjaKorzeniNieWyciekaMiedzyTestami — kontrola POZYTYWNA mechanizmu: bez niej „zero wycieków"
// nie dałoby się odróżnić od „nic nie sprawdzamy".
func TestIzolacjaKorzeniNieWyciekaMiedzyTestami(t *testing.T) {
	przed := WorkRoot
	t.Run("podtest-brudzi", func(t *testing.T) {
		zachowajKorzenie(t)
		WorkRoot = "/nieistniejace/drzewo/z/testu"
	})
	if WorkRoot != przed {
		t.Fatalf("WorkRoot wyciekł z podtestu: %q (oczekiwano %q)", WorkRoot, przed)
	}
}

// TestIzolacjaKorzeniKontrolaNegatywna — ta sama mutacja BEZ helpera MUSI przeciekać. Inaczej helper
// „działa" w teście, w którym nie było czego powstrzymać.
func TestIzolacjaKorzeniKontrolaNegatywna(t *testing.T) {
	zachowajKorzenie(t) // chroni dalsze testy przed tym, co ten test celowo brudzi
	przed := WorkRoot
	t.Run("podtest-bez-helpera", func(t *testing.T) {
		WorkRoot = "/celowo/zabrudzone"
	})
	if WorkRoot == przed {
		t.Fatal("bez helpera stan NIE przeciekł — kontrola negatywna nie ma czego wykazać")
	}
}
