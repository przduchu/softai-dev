package cli

// ~/.softai — katalog domowy SoftAI: wątki, pamięć per wątek, aktywny wskaźnik.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SoftAIHome — nadpisywalne (agent.softai_root); puste = ~/.softai.
var SoftAIHome string

// BaseSystemPrompt — prompt systemowy BEZ sekcji PAMIĘĆ (ustawiane przy starcie).
var BaseSystemPrompt string

// CurrentThreadID — aktywny wątek (kebab-case).
var CurrentThreadID = "default"

const (
	defaultThreadID   = "default"
	activeThreadFile  = "active_thread"
	threadsDirName    = "threads"
	threadMetaFile    = "meta.json"
	threadHistoryFile = "history.json"
	memoryMarker      = "\n\n=== PAMIĘĆ"
	threadMarker      = "\n\n=== WĄTEK:"
)

type threadMeta struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Created string `json:"created"`
	Updated string `json:"updated"`
}

func softAIRoot() string {
	if SoftAIHome != "" {
		return SoftAIHome
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".softai")
}

// SoftAIRootPath — publiczny accessor (TUI drafty, docs).
func SoftAIRootPath() string {
	return softAIRoot()
}

func threadsRoot() string {
	return filepath.Join(softAIRoot(), threadsDirName)
}

func threadDir(id string) string {
	return filepath.Join(threadsRoot(), sanitizeSessionID(id))
}

// ThreadMemoryDir — katalog memory aktywnego wątku.
func ThreadMemoryDir() string {
	return filepath.Join(threadDir(CurrentThreadID), "memory")
}

// InitSoftAI — tworzy ~/.softai, wątek default, migracja ze starego ~/.janusz/memory.
func InitSoftAI(customRoot string) error {
	if strings.TrimSpace(customRoot) != "" {
		SoftAIHome = customRoot
	}
	root := softAIRoot()
	if err := os.MkdirAll(threadsRoot(), 0o755); err != nil {
		return err
	}
	// aktywny wątek z pliku lub default
	activePath := filepath.Join(root, activeThreadFile)
	if data, err := os.ReadFile(activePath); err == nil {
		id := sanitizeSessionID(strings.TrimSpace(string(data)))
		if id != "" {
			CurrentThreadID = id
		}
	}
	if err := ensureThread(CurrentThreadID, titleForNewThread(CurrentThreadID, "")); err != nil {
		return err
	}
	migrateLegacyJanuszMemory()
	// Utrwal aktywny wątek (ostatnio otwarty) — przy następnym starcie wczytamy ten sam.
	return setActiveThread(CurrentThreadID)
}

func titleForNewThread(id, title string) string {
	title = strings.TrimSpace(title)
	if title != "" {
		return title
	}
	if id == defaultThreadID {
		return "Domyślny"
	}
	return id
}

func ensureThread(id, title string) error {
	id = sanitizeSessionID(id)
	if id == "" {
		id = defaultThreadID
	}
	dir := threadDir(id)
	if err := os.MkdirAll(filepath.Join(dir, "memory"), 0o755); err != nil {
		return err
	}
	metaPath := filepath.Join(dir, threadMetaFile)
	if _, err := os.Stat(metaPath); err == nil {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	meta := threadMeta{ID: id, Title: titleForNewThread(id, title), Created: now, Updated: now}
	return writeThreadMeta(meta)
}

func writeThreadMeta(meta threadMeta) error {
	meta.Updated = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(threadDir(meta.ID), threadMetaFile), data, 0o644)
}

func readThreadMeta(id string) (threadMeta, error) {
	data, err := os.ReadFile(filepath.Join(threadDir(id), threadMetaFile))
	if err != nil {
		return threadMeta{}, err
	}
	var m threadMeta
	if err := json.Unmarshal(data, &m); err != nil {
		return threadMeta{}, err
	}
	if m.ID == "" {
		m.ID = sanitizeSessionID(id)
	}
	return m, nil
}

func setActiveThread(id string) error {
	id = sanitizeSessionID(id)
	if id == "" {
		return fmt.Errorf("puste id wątku")
	}
	if err := ensureThread(id, ""); err != nil {
		return err
	}
	CurrentThreadID = id
	return os.WriteFile(filepath.Join(softAIRoot(), activeThreadFile), []byte(id+"\n"), 0o644)
}

// migrateLegacyJanuszMemory — jednorazowo: ~/.janusz/memory → threads/default/memory gdy pusto.
// Tylko przy domyślnym ~/.softai (nie przy agent.softai_root / testach z SoftAIHome).
func migrateLegacyJanuszMemory() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if softAIRoot() != filepath.Join(home, ".softai") {
		return
	}
	dst := filepath.Join(threadDir(defaultThreadID), "memory")
	if entries, err := os.ReadDir(dst); err == nil && len(entries) > 0 {
		return
	}
	src := filepath.Join(home, ".janusz", "memory")
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			continue
		}
		_ = os.WriteFile(filepath.Join(dst, e.Name()), b, 0o644)
	}
}

// ListThreads — id + tytuł.
func ListThreads() ([]threadMeta, error) {
	entries, err := os.ReadDir(threadsRoot())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []threadMeta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, err := readThreadMeta(e.Name())
		if err != nil {
			m = threadMeta{ID: e.Name(), Title: e.Name()}
		}
		out = append(out, m)
	}
	return out, nil
}

// CreateThread — nowy wątek (pusta historia + pamięć) i opcjonalnie przełączenie.
func CreateThread(id, title string, switchTo bool) (string, error) {
	id = sanitizeSessionID(id)
	if id == "" {
		id = time.Now().Format("20060102-150405")
	}
	if _, err := os.Stat(filepath.Join(threadDir(id), threadMetaFile)); err == nil {
		return "", fmt.Errorf("wątek %q już istnieje — użyj /thread switch %s", id, id)
	}
	if err := ensureThread(id, title); err != nil {
		return "", err
	}
	// nadpisz tytuł (ensureThread nie rusza istniejącego meta — tu świeży)
	_ = writeThreadMeta(threadMeta{
		ID:      id,
		Title:   titleForNewThread(id, title),
		Created: time.Now().UTC().Format(time.RFC3339),
	})
	if switchTo {
		if err := setActiveThread(id); err != nil {
			return id, err
		}
	}
	return id, nil
}

// DeleteThread — usuwa katalog wątku (nie aktywnego).
func DeleteThread(id string) error {
	id = sanitizeSessionID(id)
	if id == CurrentThreadID {
		return fmt.Errorf("nie można usunąć aktywnego wątku — najpierw /thread switch inny")
	}
	if id == defaultThreadID {
		return fmt.Errorf("nie można usunąć wątku default")
	}
	return os.RemoveAll(threadDir(id))
}

// RenameThread — zmienia tytuł meta.
func RenameThread(title string) error {
	m, err := readThreadMeta(CurrentThreadID)
	if err != nil {
		m = threadMeta{ID: CurrentThreadID, Created: time.Now().UTC().Format(time.RFC3339)}
	}
	m.Title = strings.TrimSpace(title)
	if m.Title == "" {
		return fmt.Errorf("pusty tytuł")
	}
	return writeThreadMeta(m)
}

// SaveThreadHistory — zapis historii rozmowy aktywnego wątku (bez system).
func SaveThreadHistory(history []Message) {
	dir := threadDir(CurrentThreadID)
	_ = os.MkdirAll(dir, 0o755)
	var out []Message
	for _, m := range history {
		if m.Role != "system" {
			out = append(out, m)
		}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, threadHistoryFile), data, 0o644)
	_ = os.WriteFile(filepath.Join(softAIRoot(), activeThreadFile), []byte(CurrentThreadID+"\n"), 0o644)
	if m, err := readThreadMeta(CurrentThreadID); err == nil {
		_ = writeThreadMeta(m)
	}
}

// ResumeActiveThreadHistory — historia ostatnio otwartego wątku (bez system); nil gdy pusta.
func ResumeActiveThreadHistory() []Message {
	loaded, err := LoadThreadHistory(CurrentThreadID)
	if err != nil || len(loaded) == 0 {
		return nil
	}
	return loaded
}

// ActiveThreadLabel — id + tytuł do bannera.
func ActiveThreadLabel() string {
	title := CurrentThreadID
	if m, err := readThreadMeta(CurrentThreadID); err == nil && m.Title != "" {
		title = m.Title
	}
	return CurrentThreadID + " — " + title
}

// LoadThreadHistory — wiadomości bez system.
func LoadThreadHistory(id string) ([]Message, error) {
	id = sanitizeSessionID(id)
	return loadSessionFile(filepath.Join(threadDir(id), threadHistoryFile))
}

// SystemPromptWithThreadMemory — base + sekcja PAMIĘĆ aktywnego wątku.
func SystemPromptWithThreadMemory(base string) string {
	base = StripMemorySections(base)
	idx := LoadMemoryIndex()
	tid := CurrentThreadID
	title := tid
	if m, err := readThreadMeta(tid); err == nil && m.Title != "" {
		title = m.Title
	}
	if idx == "" {
		return base + fmt.Sprintf(
			"\n\n=== WĄTEK: %s (%s) — pamięć pusta; użyj save_memory (pliki w ~/.softai/threads/%s/memory) ===",
			tid, title, tid)
	}
	return base + fmt.Sprintf(
		"\n\n=== PAMIĘĆ wątku %s — %s (pełna treść: recall_memory; katalog ~/.softai/threads/%s/memory) ===\n%s",
		tid, title, tid, idx)
}

// StripMemorySections — usuwa stare bloki PAMIĘĆ/WĄTEK z promptu.
func StripMemorySections(prompt string) string {
	for _, marker := range []string{memoryMarker, threadMarker, "\n\n=== PAMIĘĆ wątku"} {
		if i := strings.Index(prompt, marker); i >= 0 {
			prompt = prompt[:i]
		}
	}
	// legacy marker z main.go
	if i := strings.Index(prompt, "\n\n=== PAMIĘĆ (fakty"); i >= 0 {
		prompt = prompt[:i]
	}
	return prompt
}

// ApplyThreadToBrainHistory — odświeża system w brain + history[0].
func ApplyThreadToBrainHistory(brain *AgentBrain, history []Message) []Message {
	sys := SystemPromptWithThreadMemory(BaseSystemPrompt)
	if BaseSystemPrompt == "" && len(history) > 0 && history[0].Role == "system" {
		sys = SystemPromptWithThreadMemory(StripMemorySections(history[0].Content))
	}
	brain.SystemPrompt = sys
	if len(history) == 0 {
		return []Message{{Role: "system", Content: sys}}
	}
	history[0] = Message{Role: "system", Content: sys}
	return history
}

// SwitchThread — zapisuje bieżącą historię, przełącza, ładuje nową + pamięć.
func SwitchThread(brain *AgentBrain, history []Message, id string) ([]Message, error) {
	id = sanitizeSessionID(id)
	if id == "" {
		return history, fmt.Errorf("podaj id wątku")
	}
	if _, err := os.Stat(threadDir(id)); err != nil {
		return history, fmt.Errorf("brak wątku %q — /thread new %s", id, id)
	}
	SaveThreadHistory(history)
	SaveSession(history)
	if err := setActiveThread(id); err != nil {
		return history, err
	}
	loaded, err := LoadThreadHistory(id)
	if err != nil {
		// świeży wątek bez historii — OK
		loaded = nil
	}
	out := ApplyThreadToBrainHistory(brain, []Message{{Role: "system", Content: ""}})
	return append(out, loaded...), nil
}
