package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// AgentTools — rejestr narzędzi (Adapter/ACL: abstrakcyjne JSON-intencje LLM -> wywołania systemowe).
var AgentTools = []Tool{
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "list_directory",
			Description: "Listuje zawartość wskazanego katalogu na dysku dewelopera.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"path": {Type: "string", Description: "Ścieżka do katalogu (np. '.' lub '../trader')."},
				},
				Required: []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "read_file",
			Description: "Czyta pełną zawartość wskazanego pliku tekstowego lub kodu źródłowego.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"path": {Type: "string", Description: "Ścieżka do pliku."},
				},
				Required: []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "find_nearby_directory",
			Description: "BŁYSKAWICZNE wyszukiwanie rozmyte. Skanuje tylko główne foldery poziom wyżej, bez wchodzenia w głąb.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"search_phrase": {Type: "string", Description: "Nazwa szukanego katalogu (np. 'trader')."},
				},
				Required: []string{"search_phrase"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "deep_scan_directories",
			Description: "GŁĘBOKI skan dysku. Wywoływany tylko przy jawnej prośbie o przeszukanie całego drzewa projektów.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"search_phrase": {Type: "string", Description: "Szukana fraza w nazwach podkatalogów."},
				},
				Required: []string{"search_phrase"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "execute_git_command",
			Description: "Modyfikuje lub synchronizuje repozytorium (status, diff, commit, pull, push).",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"subcommand": {Type: "string", Description: "Podpolecenie git (np. 'pull origin main')."},
				},
				Required: []string{"subcommand"},
			},
		},
	},
}

func executeTool(brain *AgentBrain, name string, argsRaw json.RawMessage) string {
	var args map[string]string
	_ = json.Unmarshal(argsRaw, &args)

	switch name {
	case "list_directory":
		files, err := os.ReadDir(args["path"])
		if err != nil {
			return fmt.Sprintf("Błąd: %v", err)
		}
		var result []string
		for _, f := range files {
			result = append(result, fmt.Sprintf("- %s (dir: %v)", f.Name(), f.IsDir()))
		}
		return strings.Join(result, "\n")

	case "read_file":
		content, err := os.ReadFile(args["path"])
		if err != nil {
			return fmt.Sprintf("Błąd: %v", err)
		}
		// [#2] Cap rozmiaru: jeden duży plik (log/binarka) nie może wysadzić okna kontekstu 14B.
		if len(content) > maxReadFileBytes {
			return fmt.Sprintf("%s\n\n[UWAGA: plik obcięty — pokazano %d z %d bajtów]",
				string(content[:maxReadFileBytes]), maxReadFileBytes, len(content))
		}
		return string(content)

	case "find_nearby_directory":
		phrase := args["search_phrase"]
		results := fuzzyFindDirectories(brain, phrase, false)
		if len(results) == 0 {
			return fmt.Sprintf("Nie znaleziono w okolicy pasujących lokalizacji dla: '%s'", phrase)
		}
		return fmt.Sprintf("Znalazłem dopasowania:\n%s", strings.Join(results, "\n"))

	case "deep_scan_directories":
		phrase := args["search_phrase"]
		results := fuzzyFindDirectories(brain, phrase, true)
		if len(results) == 0 {
			return fmt.Sprintf("Głęboki skan nie zwrócił wyników dla: '%s'", phrase)
		}
		return fmt.Sprintf("Głęboki skan zakończony sukcesem. Wyniki:\n%s", strings.Join(results, "\n"))

	case "execute_git_command":
		fields := strings.Fields(args["subcommand"])
		cmd := exec.Command("git", fields...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		_ = cmd.Run()
		return fmt.Sprintf("STDOUT:\n%s\nSTDERR:\n%s", stdout.String(), stderr.String())
	}
	return "Nieznane narzędzie."
}

// maxReadFileBytes — [#2] limit odczytu pliku (ochrona okna kontekstu modelu).
const maxReadFileBytes = 64 * 1024

// parseFallbackTools — Facade/parser: wyłuskuje intencje narzędziowe z tekstu, gdy model nie użył
// natywnego tool_calls (markdown ```json, JSON w środku wypowiedzi, tablica wywołań).
// [#3] Tablica zwraca WSZYSTKIE wywołania (poprzednio po cichu ginęło wszystko poza pierwszym).
func parseFallbackTools(content string) ([]ToolCall, bool, string) {
	startObj := strings.Index(content, "{")
	startArray := strings.Index(content, "[")

	if startArray != -1 && (startObj == -1 || startArray < startObj) {
		endArray := strings.LastIndex(content, "]")
		if endArray > startArray {
			jsonCandidate := content[startArray : endArray+1]
			var listCalls []FunctionCall
			if err := json.Unmarshal([]byte(jsonCandidate), &listCalls); err == nil && len(listCalls) > 0 {
				textBefore := strings.TrimSpace(content[:startArray])
				calls := make([]ToolCall, 0, len(listCalls))
				for i, fc := range listCalls {
					if fc.Name == "" {
						continue
					}
					calls = append(calls, ToolCall{ID: fmt.Sprintf("fallback_batch_%d", i), Type: "function", Function: fc})
				}
				if len(calls) > 0 {
					return calls, true, textBefore
				}
			}
		}
	}

	endObj := strings.LastIndex(content, "}")
	if startObj != -1 && endObj != -1 && endObj > startObj {
		jsonCandidate := content[startObj : endObj+1]
		var rawCall FunctionCall
		if err := json.Unmarshal([]byte(jsonCandidate), &rawCall); err == nil && rawCall.Name != "" {
			textBeforeJson := strings.TrimSpace(content[:startObj])
			textBeforeJson = strings.TrimSuffix(textBeforeJson, "```json")
			textBeforeJson = strings.TrimSuffix(textBeforeJson, "```")
			return []ToolCall{{ID: "fallback_id", Type: "function", Function: rawCall}}, true, textBeforeJson
		}
	}
	return nil, false, content
}
