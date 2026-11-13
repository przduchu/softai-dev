package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOperatorAuthorizedScanRoot(t *testing.T) {
	zachowajKorzenie(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	WorkRoot = filepath.Join(home, "Documents", "pr", "proj")
	DocumentsRoot = filepath.Join(home, "Documents")

	if !operatorAuthorizedScanRoot("", "cokolwiek") {
		t.Fatal("pusty root OK")
	}
	if !operatorAuthorizedScanRoot(filepath.Join(home, "Documents", "x"), "szukaj trader") {
		t.Fatal("pod HOME bez wzmianki OK")
	}
	if operatorAuthorizedScanRoot(`c:\bossa`, "szukaj softai") {
		t.Fatal("obcy dysk bez polecenia — odmowa")
	}
	if !operatorAuthorizedScanRoot(`c:\bossa`, `znajdź pliki na c:\bossa`) {
		t.Fatal("operator podał c:\\bossa")
	}
	if !operatorAuthorizedScanRoot(`//asus-costam/share`, `przeszukaj //asus-costam`) {
		t.Fatal("operator podał UNC host")
	}
	if operatorAuthorizedScanRoot(`//other-pc/share`, `szukaj w domu`) {
		t.Fatal("inny share — odmowa")
	}
}
