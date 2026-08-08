package cli

// [#17 / C5] Trwała historia rozmowy: last.json, dzienne, nazwane sesje (/session).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CurrentSessionID — aktywna nazwana sesja (pusta = tylko last.json).
var CurrentSessionID string

func sessionsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".janusz", "sessions")
}

func namedSessionsDir() string {
	return filepath.Join(sessionsDir(), "named")
}

// SaveSession zapisuje last.json + dzienny + opcjonalnie named/<id>.json
// oraz zawsze historię aktywnego wątku (~/.softai) — niezależnie od ~/.janusz.
func SaveSession(history []Message) {
	SaveThreadHistory(history)
	dir := sessionsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(history, "", " ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "last.json"), data, 0o644)
	_ = os.WriteFile(filepath.Join(dir, time.Now().Format("2006-01-02")+".json"), data, 0o644)
	if CurrentSessionID != "" {
		_ = os.MkdirAll(namedSessionsDir(), 0o755)
		safe := sanitizeSessionID(CurrentSessionID)
		_ = os.WriteFile(filepath.Join(namedSessionsDir(), safe+".json"), data, 0o644)
	}
}

func sanitizeSessionID(id string) string {
	id = strings.TrimSpace(id)
	id = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, id)
	if id == "" {
		return "session"
	}
	return id
}

// LoadLastSession wczytuje last.json bez system-message.
func LoadLastSession() ([]Message, error) {
	return loadSessionFile(filepath.Join(sessionsDir(), "last.json"))
}

// LoadNamedSession wczytuje named/<id>.json.
func LoadNamedSession(id string) ([]Message, error) {
	safe := sanitizeSessionID(id)
	return loadSessionFile(filepath.Join(namedSessionsDir(), safe+".json"))
}

func loadSessionFile(path string) ([]Message, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("brak sesji (%v)", err)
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

// ListNamedSessions — lista ID.
func ListNamedSessions() ([]string, error) {
	dir := namedSessionsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".json") {
			ids = append(ids, strings.TrimSuffix(name, ".json"))
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// NewNamedSession — ustawia ID i czyści historię (zostawia system na zewnątrz).
func NewNamedSession(id string) string {
	CurrentSessionID = sanitizeSessionID(id)
	if CurrentSessionID == "" {
		CurrentSessionID = time.Now().Format("20060102-150405")
	}
	return CurrentSessionID
}
