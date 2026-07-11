// Package cli — rdzeń agentyczny softai-cli (#5: struktura GoF, czysty move z cmd/softai-cli/main.go).
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type ModeType string

const (
	ModeManual ModeType = "MANUAL"
	ModeAuto   ModeType = "AUTO"
)

// --- STRUKTURY SYSTEMOWE ---

type Message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	Name      string     `json:"name,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
	Tools    []Tool    `json:"tools,omitempty"`
}

type Tool struct {
	Type     string       `json:"type"`
	Function FunctionDesc `json:"function"`
}

type FunctionDesc struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Parameters  Parameters `json:"parameters"`
}

type Parameters struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required"`
}

type Property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

// AgentBrain — Strategy (GoF): wymienny backend wnioskowania pod wspólnym interfejsem HTTP-chat.
type AgentBrain struct {
	Model          string
	OllamaURL      string
	SystemPrompt   string
	Tools          []Tool
	AppID          string
	PrivateKeyPath string
	CurrentMode    ModeType
}

func (b *AgentBrain) Think(history []Message) (Message, error) {
	reqData, _ := json.Marshal(ChatRequest{
		Model:    b.Model,
		Messages: history,
		Stream:   false,
		Tools:    b.Tools,
	})

	resp, err := http.Post(b.OllamaURL, "application/json", bytes.NewBuffer(reqData))
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	// [#3] Błędy Ollamy nie mogą znikać po cichu: non-200 (model niezaładowany, OOM) i zepsuty JSON
	// wracają jako err z treścią — użytkownik widzi przyczynę zamiast pustej odpowiedzi.
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Message{}, fmt.Errorf("Ollama HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var result struct{ Message Message }
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Message{}, fmt.Errorf("Ollama: niepoprawny JSON odpowiedzi: %v", err)
	}
	return result.Message, nil
}
