package cli

// C5 — komendy slash: /model /think /compact /session /help /budget /compose /history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"softai-dev/internal/tui"
)

// handleSlashCommand — handled=true jeśli skonsumowano input.
// inject ≠ "" → użyj jako kolejny prompt użytkownika (po /compose).
func handleSlashCommand(brain *AgentBrain, history *[]Message, input string) (handled bool, newHist []Message, inject string) {
	if !strings.HasPrefix(input, "/") {
		return false, nil, ""
	}
	fields := strings.Fields(input)
	cmd := strings.ToLower(fields[0])
	arg := ""
	if len(fields) > 1 {
		arg = strings.Join(fields[1:], " ")
	}

	switch cmd {
	case "/help", "/?":
		fmt.Println(`Komendy:
  /compose [last]   — zaawansowany edytor promptu (TUI, PL, scroll, $EDITOR)
  /history          — przewiń całą historię sesji (TUI)
  /mode manual|auto|trusted|full
  /model [7|14|list|toggle|<nazwa>]  — przełącz model (domyślnie 14B)
  /think on|off
  /compact          — streszcz historię (LLM)
  /thread [list|new|switch|rename|delete|…]  — wątki + pamięć ~/.softai
  /session new [id] | list | load <id> | save
  /resume           — wczytaj last.json
  /budget [N]       — limit rund narzędzi (0=domyślny 100)
  /help
  exit`)
		return true, nil, ""

	case "/model":
		sub := strings.Fields(arg)
		if len(sub) == 0 || sub[0] == "?" || sub[0] == "help" {
			fmt.Printf("Aktywny model: \033[1m%s\033[0m\n", brain.Model)
			fmt.Println("  /model 7      — qwen2.5:7b (domyślny / lekki)")
			fmt.Println("  /model 14     — qwen2.5-coder:14b (lepsze tool-use)")
			fmt.Println("  /model toggle — przełącz 7 ↔ 14")
			fmt.Println("  /model list   — lista z Ollamy")
			fmt.Println("  /model <nazwa>— dowolny tag Ollamy")
			return true, nil, ""
		}
		if sub[0] == "list" {
			out, err := brain.ListModels()
			if err != nil {
				fmt.Printf("❌ modele: %v\n", err)
			} else {
				fmt.Printf("Modele Ollamy (aktywny: %s):\n%s\n", brain.Model, out)
			}
			return true, nil, ""
		}
		name := sub[0]
		if name == "set" && len(sub) > 1 {
			name = sub[1]
		}
		if name == "toggle" || name == "swap" || name == "switch" {
			cur := strings.ToLower(brain.Model)
			if strings.Contains(cur, "7b") || cur == Model7B {
				name = Model14B
			} else {
				name = Model7B
			}
		} else {
			name = ResolveModelAlias(name)
		}
		brain.Model = name
		if err := PersistModel(name); err != nil {
			fmt.Printf("🧠 Model → %s (uwaga: nie zapisano wyboru: %v)\n", name, err)
		} else {
			fmt.Printf("🧠 Model → %s (zapisano w ~/.softai/active_model)\n", name)
		}
		// Po przełączeniu 7↔14 warto dogrzać VRAM (async nie — operator i tak czeka na odpowiedź).
		if err := WarmupOllama(brain.OllamaURL, brain.Model); err != nil {
			fmt.Printf("⚠️  Preload: %v — pierwsza odpowiedź może być wolna.\n", err)
		}
		return true, nil, ""

	case "/think":
		switch strings.ToLower(strings.TrimSpace(arg)) {
		case "off", "0", "false":
			brain.ShowThink = false
			fmt.Println("🔇 Stream myślenia WYŁĄCZONY (tylko wynik końcowy / tool).")
		case "on", "1", "true", "":
			brain.ShowThink = true
			fmt.Println("🔊 Stream myślenia WŁĄCZONY.")
		default:
			fmt.Println("Użycie: /think on|off")
		}
		return true, nil, ""

	case "/compact":
		fmt.Println("⏳ Kompaktuję historię…")
		newH, err := brain.CompactHistory(*history)
		if err != nil {
			fmt.Printf("❌ compact: %v\n", err)
			return true, nil, ""
		}
		fmt.Printf("✅ Historia: %d → %d wiadomości.\n", len(*history), len(newH))
		SaveSession(newH)
		return true, newH, ""

	case "/session":
		sub := strings.Fields(arg)
		if len(sub) == 0 || sub[0] == "?" || sub[0] == "help" {
			fmt.Printf("Sesja: id=%q\n", CurrentSessionID)
			fmt.Println("  /session new [id] | list | load <id> | save")
			return true, nil, ""
		}
		switch sub[0] {
		case "new":
			id := ""
			if len(sub) > 1 {
				id = sub[1]
			}
			id = NewNamedSession(id)
			sys := (*history)[0]
			fmt.Printf("🆕 Nowa sesja: %s\n", id)
			return true, []Message{sys}, ""
		case "list":
			ids, err := ListNamedSessions()
			if err != nil {
				fmt.Printf("❌ %v\n", err)
				return true, nil, ""
			}
			if len(ids) == 0 {
				fmt.Println("(brak nazwanych sesji)")
				return true, nil, ""
			}
			fmt.Println("Sesje:")
			for _, id := range ids {
				mark := ""
				if id == CurrentSessionID {
					mark = " ← aktywna"
				}
				fmt.Printf("  - %s%s\n", id, mark)
			}
			return true, nil, ""
		case "load":
			if len(sub) < 2 {
				fmt.Println("Użycie: /session load <id>")
				return true, nil, ""
			}
			loaded, err := LoadNamedSession(sub[1])
			if err != nil {
				fmt.Printf("❌ %v\n", err)
				return true, nil, ""
			}
			CurrentSessionID = sanitizeSessionID(sub[1])
			sys := (*history)[0]
			fmt.Printf("📂 Załadowano sesję %s (%d msg).\n", CurrentSessionID, len(loaded))
			return true, append([]Message{sys}, loaded...), ""
		case "save":
			SaveSession(*history)
			fmt.Printf("💾 Zapisano (last + named=%q).\n", CurrentSessionID)
			return true, nil, ""
		default:
			fmt.Println("Użycie: /session new|list|load|save")
			return true, nil, ""
		}

	case "/budget":
		if arg == "" {
			n := brain.RoundBudget
			if n == 0 {
				n = maxToolRounds
			}
			fmt.Printf("Budżet rund narzędzi: %d (maxToolRounds=%d)\n", n, maxToolRounds)
			return true, nil, ""
		}
		var n int
		if _, err := fmt.Sscanf(arg, "%d", &n); err != nil || n < 0 {
			fmt.Println("Użycie: /budget [N]  (0 = domyślne 100)")
			return true, nil, ""
		}
		brain.RoundBudget = n
		fmt.Printf("📊 Budżet rund → %d\n", n)
		return true, nil, ""

	case "/compose", "/c":
		initial := ""
		sub := strings.Fields(arg)
		if len(sub) > 0 && (sub[0] == "last" || sub[0] == "prev") {
			initial = lastUserPrompt(*history)
			if initial == "" {
				if b, err := os.ReadFile(filepath.Join(SoftAIRootPath(), "drafts", "last_sent.md")); err == nil {
					initial = string(b)
				}
			}
		}
		fmt.Println("📝 Otwieram SoftAI Compose (TUI)…")
		text, ok, err := tui.RunCompose(initial, CurrentThreadID, SoftAIRootPath())
		if err != nil {
			fmt.Printf("❌ compose: %v\n", err)
			return true, nil, ""
		}
		if !ok || strings.TrimSpace(text) == "" {
			fmt.Println("Compose anulowany.")
			return true, nil, ""
		}
		fmt.Printf("📤 Compose → wysyłam %d znaków do Janusza…\n", len([]rune(text)))
		return true, nil, text

	case "/history", "/hist", "/scroll":
		var lines []tui.HistoryLine
		for _, m := range *history {
			lines = append(lines, tui.HistoryLine{Role: m.Role, Name: m.Name, Content: m.Content})
		}
		fmt.Println("📜 Otwieram SoftAI History (TUI)…")
		if err := tui.RunHistory(lines, CurrentThreadID); err != nil {
			fmt.Printf("❌ history: %v\n", err)
		}
		return true, nil, ""

	case "/thread", "/watek", "/wątek":
		h, nh := handleThreadCommand(brain, history, arg)
		return h, nh, ""
	}
	return false, nil, ""
}

func lastUserPrompt(history []Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" && strings.TrimSpace(history[i].Content) != "" {
			return history[i].Content
		}
	}
	return ""
}

func handleThreadCommand(brain *AgentBrain, history *[]Message, arg string) (bool, []Message) {
	sub := strings.Fields(arg)
	if len(sub) == 0 || sub[0] == "?" || sub[0] == "help" {
		title := CurrentThreadID
		if m, err := readThreadMeta(CurrentThreadID); err == nil && m.Title != "" {
			title = m.Title
		}
		fmt.Printf("Wątek: \033[1;34m%s\033[0m (%s)\n", CurrentThreadID, title)
		fmt.Printf("Pamięć: %s\n", ThreadMemoryDir())
		fmt.Println("  /thread list")
		fmt.Println("  /thread new <id> [tytuł…]     — utwórz i przełącz")
		fmt.Println("  /thread switch <id>           — przełącz (historia+pamięć)")
		fmt.Println("  /thread rename <tytuł…>")
		fmt.Println("  /thread delete <id>")
		fmt.Println("  /thread <id>                  — skrót = switch")
		return true, nil
	}

	switch sub[0] {
	case "list", "ls":
		list, err := ListThreads()
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			return true, nil
		}
		if len(list) == 0 {
			fmt.Println("(brak wątków)")
			return true, nil
		}
		fmt.Println("Wątki (~/.softai/threads):")
		for _, t := range list {
			mark := ""
			if t.ID == CurrentThreadID {
				mark = " ← aktywny"
			}
			fmt.Printf("  - %-24s %s%s\n", t.ID, t.Title, mark)
		}
		return true, nil

	case "new", "create":
		if len(sub) < 2 {
			fmt.Println("Użycie: /thread new <id> [tytuł…]")
			return true, nil
		}
		id := sub[1]
		title := strings.Join(sub[2:], " ")
		SaveThreadHistory(*history)
		newID, err := CreateThread(id, title, true)
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			return true, nil
		}
		out := ApplyThreadToBrainHistory(brain, []Message{{Role: "system", Content: ""}})
		fmt.Printf("🆕 Wątek \033[1;34m%s\033[0m — świeża historia, pamięć w %s\n", newID, ThreadMemoryDir())
		return true, out

	case "switch", "use", "go":
		if len(sub) < 2 {
			fmt.Println("Użycie: /thread switch <id>")
			return true, nil
		}
		newH, err := SwitchThread(brain, *history, sub[1])
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			return true, nil
		}
		fmt.Printf("🔀 Wątek → \033[1;34m%s\033[0m (%d msg, pamięć: %s)\n",
			CurrentThreadID, len(newH)-1, ThreadMemoryDir())
		return true, newH

	case "rename":
		title := strings.TrimSpace(strings.Join(sub[1:], " "))
		if title == "" {
			fmt.Println("Użycie: /thread rename <tytuł>")
			return true, nil
		}
		if err := RenameThread(title); err != nil {
			fmt.Printf("❌ %v\n", err)
			return true, nil
		}
		*history = ApplyThreadToBrainHistory(brain, *history)
		fmt.Printf("✏️  Tytuł wątku %s → %s\n", CurrentThreadID, title)
		return true, *history

	case "delete", "rm":
		if len(sub) < 2 {
			fmt.Println("Użycie: /thread delete <id>")
			return true, nil
		}
		if err := DeleteThread(sub[1]); err != nil {
			fmt.Printf("❌ %v\n", err)
			return true, nil
		}
		fmt.Printf("🗑️  Usunięto wątek %s\n", sanitizeSessionID(sub[1]))
		return true, nil

	default:
		// /thread <id> = switch
		newH, err := SwitchThread(brain, *history, sub[0])
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			fmt.Println("Użycie: /thread list|new|switch|rename|delete")
			return true, nil
		}
		fmt.Printf("🔀 Wątek → \033[1;34m%s\033[0m (%d msg)\n", CurrentThreadID, len(newH)-1)
		return true, newH
	}
}
