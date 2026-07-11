package cli

// [#16 CLI-parity] Podgląd zmian przed potwierdzeniem edit_file/write_file — operator widzi
// czytelny diff (czerwone -, zielone +) zamiast surowego JSON-a argumentów.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const previewMaxLines = 60

func colorLines(text, prefix, color string) string {
	var out []string
	for _, ln := range strings.Split(text, "\n") {
		out = append(out, color+prefix+ln+"\033[0m")
	}
	return strings.Join(out, "\n")
}

// RenderChangePreview — czytelny podgląd dla narzędzi zapisu; dla innych narzędzi zwraca "".
func RenderChangePreview(name string, argsRaw json.RawMessage) string {
	var args map[string]string
	_ = json.Unmarshal(argsRaw, &args)

	switch name {
	case "edit_file":
		oldS, newS := args["old_string"], args["new_string"]
		if oldS == "" {
			return ""
		}
		return fmt.Sprintf("📝 \033[1mPodgląd edycji %s:\033[0m\n%s\n%s\n",
			args["path"],
			truncateLines(colorLines(oldS, "- ", "\033[31m"), previewMaxLines),
			truncateLines(colorLines(newS, "+ ", "\033[32m"), previewMaxLines))

	case "write_file":
		path, content := args["path"], args["content"]
		if existing, err := os.ReadFile(path); err == nil {
			return fmt.Sprintf("📝 \033[1mNadpisanie %s\033[0m (%d B -> %d B). Nowa treść (początek):\n%s\n",
				path, len(existing), len(content),
				truncateLines(colorLines(content, "+ ", "\033[32m"), previewMaxLines))
		}
		return fmt.Sprintf("📝 \033[1mNowy plik %s\033[0m (%d B):\n%s\n",
			path, len(content),
			truncateLines(colorLines(content, "+ ", "\033[32m"), previewMaxLines))
	}
	return ""
}

func truncateLines(text string, max int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= max {
		return text
	}
	return strings.Join(lines[:max], "\n") + fmt.Sprintf("\n\033[33m… (+%d linii)\033[0m", len(lines)-max)
}
