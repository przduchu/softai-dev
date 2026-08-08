package cli

// C5 — komendy slash: /model /think /compact /session /help /budget

import (
	"fmt"
	"strings"
)

// handleSlashCommand — true jeśli skonsumowano input (nie idzie do LLM).
func handleSlashCommand(brain *AgentBrain, history *[]Message, input string) (bool, []Message) {
	if !strings.HasPrefix(input, "/") {
		return false, nil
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
  /mode manual|auto|trusted|full
  /model list | /model set <nazwa>
  /think on|off
  /compact          — streszcz historię (LLM)
  /session new [id] | list | load <id> | save
  /resume           — wczytaj last.json
  /budget [N]       — limit rund narzędzi (0=domyślny 100)
  /help
  exit`)
		return true, nil

	case "/model":
		sub := strings.Fields(arg)
		if len(sub) == 0 || sub[0] == "list" || sub[0] == "?" {
			out, err := brain.ListModels()
			if err != nil {
				fmt.Printf("❌ modele: %v\n", err)
			} else {
				fmt.Printf("Modele Ollamy (aktywny: %s):\n%s\n", brain.Model, out)
			}
			return true, nil
		}
		if sub[0] == "set" && len(sub) > 1 {
			brain.Model = sub[1]
			fmt.Printf("🧠 Model → %s\n", brain.Model)
			return true, nil
		}
		// /model nazwa
		brain.Model = sub[0]
		fmt.Printf("🧠 Model → %s\n", brain.Model)
		return true, nil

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
		return true, nil

	case "/compact":
		fmt.Println("⏳ Kompaktuję historię…")
		newH, err := brain.CompactHistory(*history)
		if err != nil {
			fmt.Printf("❌ compact: %v\n", err)
			return true, nil
		}
		fmt.Printf("✅ Historia: %d → %d wiadomości.\n", len(*history), len(newH))
		SaveSession(newH)
		return true, newH

	case "/session":
		sub := strings.Fields(arg)
		if len(sub) == 0 || sub[0] == "?" || sub[0] == "help" {
			fmt.Printf("Sesja: id=%q\n", CurrentSessionID)
			fmt.Println("  /session new [id] | list | load <id> | save")
			return true, nil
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
			return true, []Message{sys}
		case "list":
			ids, err := ListNamedSessions()
			if err != nil {
				fmt.Printf("❌ %v\n", err)
				return true, nil
			}
			if len(ids) == 0 {
				fmt.Println("(brak nazwanych sesji)")
				return true, nil
			}
			fmt.Println("Sesje:")
			for _, id := range ids {
				mark := ""
				if id == CurrentSessionID {
					mark = " ← aktywna"
				}
				fmt.Printf("  - %s%s\n", id, mark)
			}
			return true, nil
		case "load":
			if len(sub) < 2 {
				fmt.Println("Użycie: /session load <id>")
				return true, nil
			}
			loaded, err := LoadNamedSession(sub[1])
			if err != nil {
				fmt.Printf("❌ %v\n", err)
				return true, nil
			}
			CurrentSessionID = sanitizeSessionID(sub[1])
			sys := (*history)[0]
			fmt.Printf("📂 Załadowano sesję %s (%d msg).\n", CurrentSessionID, len(loaded))
			return true, append([]Message{sys}, loaded...)
		case "save":
			SaveSession(*history)
			fmt.Printf("💾 Zapisano (last + named=%q).\n", CurrentSessionID)
			return true, nil
		default:
			fmt.Println("Użycie: /session new|list|load|save")
			return true, nil
		}

	case "/budget":
		if arg == "" {
			n := brain.RoundBudget
			if n == 0 {
				n = maxToolRounds
			}
			fmt.Printf("Budżet rund narzędzi: %d (maxToolRounds=%d)\n", n, maxToolRounds)
			return true, nil
		}
		var n int
		if _, err := fmt.Sscanf(arg, "%d", &n); err != nil || n < 0 {
			fmt.Println("Użycie: /budget [N]  (0 = domyślne 100)")
			return true, nil
		}
		brain.RoundBudget = n
		fmt.Printf("📊 Budżet rund → %d\n", n)
		return true, nil
	}
	return false, nil
}
