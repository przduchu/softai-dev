// Package cli — rdzeń agentyczny softai-cli (#5: struktura GoF, czysty move z cmd/softai-cli/main.go).
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Timeouty HTTP do Ollamy.
// Nagłówki muszą znieść cold-load / swap modelu na LAN (zdarza się >60s zanim Ollama
// w ogóle wyśle Response headers — wtedy CLI raportowało „timeout awaiting response headers”).
// Client.Timeout = cały request (dial+headers+stream), więc musi być wyraźnie dłuższy niż header.
const (
	defaultOllamaDialTimeout   = 15 * time.Second
	defaultOllamaHeaderTimeout = 15 * time.Minute // cold-load 14B na LAN bywa >5 min
	defaultOllamaStreamTimeout = 25 * time.Minute
)

var (
	ollamaDialTimeout   = defaultOllamaDialTimeout
	ollamaHeaderTimeout = defaultOllamaHeaderTimeout
	ollamaStreamTimeout = defaultOllamaStreamTimeout
	ollamaHTTPClient    = newOllamaHTTPClient()
)

func newOllamaHTTPClient() *http.Client {
	return &http.Client{
		Timeout: ollamaStreamTimeout,
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: ollamaDialTimeout}).DialContext,
			ResponseHeaderTimeout: ollamaHeaderTimeout,
		},
	}
}

// ConfigureOllamaTimeouts — opcjonalnie z config.properties (sekundy; 0 = zostaw default).
func ConfigureOllamaTimeouts(dialSec, headerSec, streamSec int) {
	if dialSec > 0 {
		ollamaDialTimeout = time.Duration(dialSec) * time.Second
	}
	if headerSec > 0 {
		ollamaHeaderTimeout = time.Duration(headerSec) * time.Second
	}
	if streamSec > 0 {
		ollamaStreamTimeout = time.Duration(streamSec) * time.Second
	}
	ollamaHTTPClient = newOllamaHTTPClient()
}

type ModeType string

const (
	ModeManual  ModeType = "MANUAL"  // każde narzędzie za potwierdzeniem
	ModeAuto    ModeType = "AUTO"    // Guard: git mutacje + zapis poza WorkRoot
	ModeTrusted ModeType = "TRUSTED" // jak AUTO, ale zapis poza WorkRoot bez pytania; git nadal pyta
	ModeFull    ModeType = "FULL"    // zero pytań (także git) — świadomie
)

// ParseMode — normalizuje string z /mode lub config agent.start_mode.
// Nieznane wartości → ModeManual + ok=false.
func ParseMode(s string) (ModeType, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "manual", "man":
		return ModeManual, true
	case "auto":
		return ModeAuto, true
	case "trusted", "trust":
		return ModeTrusted, true
	case "full":
		return ModeFull, true
	default:
		return ModeManual, false
	}
}

// IsAutonomous — tryby bez pytania o zwykłe narzędzia (AUTO/TRUSTED/FULL).
func (m ModeType) IsAutonomous() bool {
	return m == ModeAuto || m == ModeTrusted || m == ModeFull
}

// NextMode — cykl Ctrl+T: manual → auto → trusted → full → manual.
func (m ModeType) NextMode() ModeType {
	switch m {
	case ModeManual:
		return ModeAuto
	case ModeAuto:
		return ModeTrusted
	case ModeTrusted:
		return ModeFull
	default:
		return ModeManual
	}
}

// Label — krótka etykieta do promptu/bannera.
func (m ModeType) Label() string {
	switch m {
	case ModeAuto:
		return "AUTO"
	case ModeTrusted:
		return "TRUSTED"
	case ModeFull:
		return "FULL"
	default:
		return "MANUAL"
	}
}

// Describe — jednozdaniowy opis poziomu autonomii.
func (m ModeType) Describe() string {
	switch m {
	case ModeAuto:
		return "autonomia dyskowa; mutacje git/github + zapis poza sandboxem wymagają potwierdzenia"
	case ModeTrusted:
		return "zapis wszędzie OK; mutacje git/github nadal wymagają potwierdzenia"
	case ModeFull:
		return "ZERO pytań — także git/github (świadomie)"
	default:
		return "każde narzędzie wymaga potwierdzenia"
	}
}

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
	ShowThink      bool // C5: /think on|off — stream tokenów na terminal (default true)
	RoundBudget    int  // C5: max rund tool/query (0 = maxToolRounds)
}

// TagsURL — endpoint /api/tags z bazowego ollama.url (.../api/chat → .../api/tags).
func (b *AgentBrain) TagsURL() string {
	u := b.OllamaURL
	if i := strings.Index(u, "/api/"); i >= 0 {
		return u[:i] + "/api/tags"
	}
	return strings.TrimRight(u, "/") + "/api/tags"
}

// ListModels — lista modeli Ollamy.
func (b *AgentBrain) ListModels() (string, error) {
	resp, err := ollamaHTTPClient.Get(b.TagsURL())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Models) == 0 {
		return "(brak modeli — ollama pull …)", nil
	}
	var names []string
	for _, m := range parsed.Models {
		mark := ""
		if m.Name == b.Model {
			mark = "  ← aktywny"
		}
		names = append(names, "- "+m.Name+mark)
	}
	return strings.Join(names, "\n"), nil
}

// CompactHistory — C5: prosi LLM o streszczenie (bez tools), zostawia system + summary.
func (b *AgentBrain) CompactHistory(history []Message) ([]Message, error) {
	if len(history) < 3 {
		return history, nil
	}
	sys := history[0]
	var sb strings.Builder
	sb.WriteString("Streść poniższą rozmowę po polsku w 8–15 zdaniach: cele, decyzje, ścieżki plików, otwarte zadania. Bez ozdobników.\n\n")
	for _, m := range history[1:] {
		sb.WriteString(m.Role)
		sb.WriteString(": ")
		if len(m.Content) > 800 {
			sb.WriteString(m.Content[:800])
			sb.WriteString("…")
		} else {
			sb.WriteString(m.Content)
		}
		sb.WriteString("\n")
	}
	tmpTools := b.Tools
	b.Tools = nil
	msg, err := b.Think([]Message{
		{Role: "system", Content: "Jesteś streszczaczem kontekstu. Odpowiadasz samym streszczeniem."},
		{Role: "user", Content: sb.String()},
	}, nil)
	b.Tools = tmpTools
	if err != nil {
		return history, err
	}
	return []Message{
		sys,
		{Role: "user", Content: "[STRESZCZENIE SESJI — kontynuuj pracę z tym kontekstem]\n" + msg.Content},
	}, nil
}

// Think — [#15] streaming: fragmenty treści lecą do onDelta NA ŻYWO (token-po-tokenie w terminalu),
// pełna wiadomość (treść + tool_calls) składana i zwracana po zakończeniu strumienia.
// onDelta może być nil (tryb cichy — np. przyszły serwer webhook).
func (b *AgentBrain) Think(history []Message, onDelta func(string)) (Message, error) {
	reqData, _ := json.Marshal(ChatRequest{
		Model:    b.Model,
		Messages: history,
		Stream:   true,
		Tools:    b.Tools,
	})

	req, err := http.NewRequest(http.MethodPost, b.OllamaURL, bytes.NewBuffer(reqData))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ollamaHTTPClient.Do(req)
	if err != nil {
		return Message{}, formatOllamaTransportError(b.OllamaURL, b.Model, err)
	}
	defer resp.Body.Close()

	// [#3] Błędy Ollamy nie mogą znikać po cichu: non-200 (model niezaładowany, OOM) i zepsuty JSON
	// wracają jako err z treścią — użytkownik widzi przyczynę zamiast pustej odpowiedzi.
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Message{}, formatOllamaHTTPError(b.OllamaURL, b.Model, resp.StatusCode, string(body))
	}

	// [#15] Odpowiedź streamowana to JSON-lines: {"message":{...},"done":false} ... {"done":true}.
	var full Message
	var contentSb strings.Builder
	dec := json.NewDecoder(resp.Body)
	gotChunk := false
	for {
		var chunk struct {
			Message Message `json:"message"`
			Done    bool    `json:"done"`
		}
		if err := dec.Decode(&chunk); err != nil {
			if err == io.EOF && gotChunk {
				break
			}
			return Message{}, fmt.Errorf("Ollama: niepoprawny JSON strumienia: %v", err)
		}
		gotChunk = true
		if chunk.Message.Role != "" {
			full.Role = chunk.Message.Role
		}
		if chunk.Message.Content != "" {
			contentSb.WriteString(chunk.Message.Content)
			if onDelta != nil {
				onDelta(chunk.Message.Content)
			}
		}
		if len(chunk.Message.ToolCalls) > 0 {
			full.ToolCalls = append(full.ToolCalls, chunk.Message.ToolCalls...)
		}
		if chunk.Done {
			break
		}
	}
	full.Content = contentSb.String()
	if full.Role == "" {
		full.Role = "assistant"
	}
	return full, nil
}
