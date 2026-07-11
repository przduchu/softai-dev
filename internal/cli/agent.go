package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/chzyer/readline"
)

func getPromptPrefix(mode ModeType) string {
	if mode == ModeAuto {
		return "🤖 [\033[1;31mAUTO 🔥\033[0m] 👤 \033[1;36mTy\033[0m > "
	}
	return "⚙️  [\033[1;32mMANUAL\033[0m] 👤 \033[1;36mTy\033[0m > "
}

// RunSession — interaktywna pętla agentyczna (REPL): wejście operatora -> Think -> narzędzia -> wynik.
// Czysty move pętli z main() (#5); zachowanie identyczne z V2.
func RunSession(brain *AgentBrain, history []Message) error {
	rl, err := readline.NewEx(&readline.Config{
		Prompt:          getPromptPrefix(brain.CurrentMode),
		HistoryFile:     "/tmp/janusz_cli_history.tmp",
		InterruptPrompt: "^C",
		EOFPrompt:       "exit",
	})
	if err != nil {
		return err
	}
	defer rl.Close()

	rl.Config.SetListener(func(line []rune, pos int, key rune) (newLine []rune, newPos int, ok bool) {
		if key == 20 { // Ctrl+T
			if brain.CurrentMode == ModeManual {
				brain.CurrentMode = ModeAuto
				fmt.Println("\n🔄 \033[1;31m[Mode Switch] Switched to AUTOMATIC mode (No confirmation prompts) 🔥\033[0m")
			} else {
				brain.CurrentMode = ModeManual
				fmt.Println("\n🔄 \033[1;32m[Mode Switch] Switched to MANUAL mode (Confirmation required) ⚙️\033[0m")
			}
			rl.SetPrompt(getPromptPrefix(brain.CurrentMode))
			rl.Refresh()
			return line, pos, true
		}
		return line, pos, false
	})

	for {
		userInput, err := rl.Readline()
		if err == readline.ErrInterrupt {
			if len(userInput) == 0 {
				break
			}
			continue
		} else if err == io.EOF {
			break
		}

		userInputTrimmed := strings.TrimSpace(userInput)
		if userInputTrimmed == "" {
			continue
		}

		if strings.HasPrefix(userInputTrimmed, "/mode ") {
			targetMode := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(userInputTrimmed, "/mode")))
			if targetMode == "auto" {
				brain.CurrentMode = ModeAuto
				fmt.Println("🔄 Tryb zmieniony na: \033[1;31mAUTO (Pełna autonomia) 🔥\033[0m")
			} else if targetMode == "manual" {
				brain.CurrentMode = ModeManual
				fmt.Println("🔄 Tryb zmieniony na: \033[1;32mMANUAL (Wymagane zatwierdzenie) ⚙️\033[0m")
			} else {
				fmt.Println("❌ Nieznany tryb. Dostępne: /mode auto | /mode manual")
			}
			rl.SetPrompt(getPromptPrefix(brain.CurrentMode))
			rl.Refresh()
			continue
		}

		if userInputTrimmed == "exit" || userInputTrimmed == "quit" {
			break
		}

		history = append(history, Message{Role: "user", Content: userInputTrimmed})

	executeRound:
		resultMessage, err := brain.Think(history)
		if err != nil {
			fmt.Println("\n❌ Błąd Ollamy: Brak połączenia z lokalną instancją LLM.")
			continue
		}

		isToolCall := len(resultMessage.ToolCalls) > 0
		var fallbackCall ToolCall

		if !isToolCall {
			var found bool
			fallbackCall, found, resultMessage.Content = parseFallbackTool(resultMessage.Content)
			if found {
				isToolCall = true
			}
		}

		if isToolCall {
			var callsToExecute []ToolCall
			if len(resultMessage.ToolCalls) > 0 {
				callsToExecute = resultMessage.ToolCalls
				history = append(history, resultMessage)
			} else {
				callsToExecute = []ToolCall{fallbackCall}
				msgWithTool := resultMessage
				msgWithTool.ToolCalls = callsToExecute
				msgWithTool.Content = ""
				history = append(history, msgWithTool)
			}

			for _, tool := range callsToExecute {
				var args map[string]string
				_ = json.Unmarshal(tool.Function.Arguments, &args)
				if path, ok := args["path"]; ok {
					if strings.HasPrefix(path, "documents/") || strings.HasPrefix(path, "./documents/") {
						fixedPath := strings.Replace(path, "documents/", "/mnt/c/Users/przem/Documents/", 1)
						fixedPath = strings.Replace(fixedPath, "./", "", 1)
						args["path"] = fixedPath
						newArgsBytes, _ := json.Marshal(args)
						tool.Function.Arguments = json.RawMessage(newArgsBytes)
					}
				}

				if brain.CurrentMode == ModeManual {
					fmt.Printf("\n⚠️  [Żądanie Autononii] Janusz chce uruchomić narzędzie: \033[1;35m%s %s\033[0m\n", tool.Function.Name, string(tool.Function.Arguments))
					fmt.Print("🤔 Naciśnij [ENTER] aby zezwolić, lub wpisz cokolwiek innego aby zablokować: ")

					approval, errApp := rl.Readline()
					if errApp != nil || strings.TrimSpace(approval) != "" {
						fmt.Println("❌ \033[1;31m[Blokada] Wykonanie narzędzia przerwane przez operatora.\033[0m")
						history = append(history, Message{
							Role:    "user",
							Content: fmt.Sprintf("[OPERATOR BLOCK]: Odmówiłem dostępu do wykonania narzędzia '%s'.", tool.Function.Name),
						})
						continue
					}
				}

				fmt.Printf("⚙️  \033[35m[Autonomia Real-time]\033[0m Executing: %s %s\n", tool.Function.Name, string(tool.Function.Arguments))
				toolResult := executeTool(brain, tool.Function.Name, tool.Function.Arguments)

				history = append(history, Message{
					Role:    "user",
					Content: fmt.Sprintf("[SYSTEM TOOL EXECUTION SUCCESS FOR '%s']:\n%s", tool.Function.Name, toolResult),
				})
			}
			goto executeRound
		}

		if resultMessage.Content != "" {
			fmt.Printf("🤖 \033[1;32mJanusz\033[0m > %s\n\n", resultMessage.Content)
			history = append(history, resultMessage)
		}
	}
	return nil
}
