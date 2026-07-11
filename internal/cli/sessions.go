package cli

// [#17 CLI-parity] Trwała historia rozmowy: zapis po każdej wymianie, /resume po restarcie.
// Osobne od pamięci FAKTÓW (epic #12/F2) — to pamięć ROZMOWY.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func sessionsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".janusz", "sessions")
}

// SaveSession zapisuje pełną historię (bez przycinania #2 — do promptu idzie przycięta kopia,
// na dysk pełna). Best-effort: błąd zapisu nie wywraca sesji.
func SaveSession(history []Message) {
	dir := sessionsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(history, "", " ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "last.json"), data, 0o644)
	// kopia dzienna (transcript JSON per data — do przeglądu/archiwum)
	_ = os.WriteFile(filepath.Join(dir, time.Now().Format("2006-01-02")+".json"), data, 0o644)
}

// LoadLastSession wczytuje ostatnią sesję; zwraca wiadomości BEZ system-message
// (aktualny system+kanon pochodzi z bieżącej konfiguracji, nie z archiwum).
func LoadLastSession() ([]Message, error) {
	data, err := os.ReadFile(filepath.Join(sessionsDir(), "last.json"))
	if err != nil {
		return nil, fmt.Errorf("brak zapisanej sesji (%v)", err)
	}
	var msgs []Message
	if err := json.Unmarshal(data, &msgs); err != nil {
		return nil, fmt.Errorf("uszkodzony plik sesji: %v", err)
	}
	var out []Message
	for _, m := range msgs {
		if m.Role != "system" {
			out = append(out, m)
		}
	}
	return out, nil
}
