package cli

// Skróty modeli 7B/14B + trwały wybór w ~/.softai/active_model.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	Model7B         = "qwen2.5:7b"
	Model14B        = "qwen2.5-coder:14b"
	activeModelFile = "active_model"
)

// ResolveModelAlias — /model 7|14|7b|14b|fast|coder → pełna nazwa Ollamy.
func ResolveModelAlias(s string) string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "7", "7b", "small", "fast", "lite":
		return Model7B
	case "14", "14b", "coder", "big", "default", "dev":
		return Model14B
	case "toggle", "swap", "switch":
		return "" // obsługa w /model
	default:
		return s
	}
}

func activeModelPath() string {
	return filepath.Join(softAIRoot(), activeModelFile)
}

// LoadPersistedModel — ostatni wybór z ~/.softai (pusty = brak).
func LoadPersistedModel() string {
	b, err := os.ReadFile(activeModelPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// PersistModel — zapisz wybór (przetrwa restart CLI).
func PersistModel(model string) error {
	model = strings.TrimSpace(model)
	if model == "" {
		return fmt.Errorf("pusta nazwa modelu")
	}
	if err := os.MkdirAll(softAIRoot(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(activeModelPath(), []byte(model+"\n"), 0o644)
}

// ResolveStartupModel — kolejność: ~/.softai/active_model → config → default 14B.
func ResolveStartupModel(fromConfig string) string {
	if m := LoadPersistedModel(); m != "" {
		return ResolveModelAlias(m)
	}
	if m := strings.TrimSpace(fromConfig); m != "" {
		return ResolveModelAlias(m)
	}
	return Model14B
}
