package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chzyer/readline"
)

// [#2] Limity pętli agentycznej: max rund narzędziowych na jedno zapytanie + budżet znaków historii
// (ochrona przed zapętlonym modelem i przepełnieniem okna kontekstu).
// isStallReply — [#36] zdegenerowana odpowiedź kończąca turę mimo dostępnych wyników narzędzi:
// krótkie papugowanie frazy kanonu ("Nie wiem / nie zweryfikowałem") lub pytanie o zgodę w AUTO.
func isStallReply(content string) bool {
	c := strings.ToLower(strings.TrimSpace(content))
	if len([]rune(c)) > 160 {
		return false // pełnoprawna odpowiedź z frazą w środku to nie stall
	}
	return strings.Contains(c, "czy mogę kontynuować") ||
		(strings.Contains(c, "nie wiem") && strings.Contains(c, "nie zweryfikowałem"))
}

const (
	maxToolRounds      = 15
	historyCharBudget  = 100000 // [#34] 60k wycinał polecenie operatora po 1 dużym read_file; qwen ma 32k tokenów
)

// trimHistory przycina najstarsze wymiany (zachowując wiadomość system na pozycji 0), aż suma
// znaków zmieści się w budżecie. [#2]
func trimHistory(history []Message, budget int) []Message {
	total := 0
	for _, m := range history {
		total += len(m.Content)
	}
	for total > budget && len(history) > 2 {
		removed := history[1]
		history = append(history[:1], history[2:]...)
		total -= len(removed.Content)
	}
	return history
}

func getPromptPrefix(mode ModeType) string {
	if mode == ModeAuto {
		return "🤖 [\033[1;31mAUTO 🔥\033[0m] 👤 \033[1;36mTy\033[0m > "
	}
	return "⚙️  [\033[1;32mMANUAL\033[0m] 👤 \033[1;36mTy\033[0m > "
}

// SimpleInput — [#33/#28] tryb prostego wejścia (config ui.simple_input=1): czysty stdin zamiast
// readline. Zero przerysowań promptu przy wklejaniu/zawijaniu długich linii (bug #28), pełna
// przewidywalność wpisywania. Kosztem: brak strzałek/historii/Ctrl+T (jest /mode auto).
var SimpleInput bool

// RunSession — interaktywna pętla agentyczna (REPL): wejście operatora -> Think -> narzędzia -> wynik.
// Czysty move pętli z main() (#5); zachowanie identyczne z V2.
func RunSession(brain *AgentBrain, history []Message) error {
	var rl *readline.Instance
	var stdin *bufio.Reader
	var err error
	if SimpleInput {
		stdin = bufio.NewReader(os.Stdin)
	} else {
		rl, err = readline.NewEx(&readline.Config{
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
	}

	// readInput — wspólna ścieżka wejścia (główny prompt I potwierdzenia narzędzi) dla obu trybów.
	readInput := func(prompt string) (string, error) {
		if SimpleInput {
			fmt.Print(prompt)
			line, e := stdin.ReadString('\n')
			return strings.TrimRight(line, "\r\n"), e
		}
		if prompt != "" {
			rl.SetPrompt(prompt)
			defer func() { rl.SetPrompt(getPromptPrefix(brain.CurrentMode)) }()
		}
		return rl.Readline()
	}

	for {
		userInput, err := readInput(getPromptPrefix(brain.CurrentMode))
		if !SimpleInput && err == readline.ErrInterrupt {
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

		// [#17] wznowienie ostatniej rozmowy po restarcie CLI
		if userInputTrimmed == "/resume" {
			loaded, errL := LoadLastSession()
			if errL != nil {
				fmt.Printf("❌ %v\n", errL)
			} else {
				history = append(history[:1], loaded...) // [0]=aktualny system+kanon, reszta z archiwum
				fmt.Printf("🔁 Wznowiono sesję: %d wiadomości.\n", len(loaded))
			}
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
			if rl != nil {
				rl.SetPrompt(getPromptPrefix(brain.CurrentMode))
				rl.Refresh()
			}
			continue
		}

		if userInputTrimmed == "exit" || userInputTrimmed == "quit" {
			break
		}

		history = append(history, Message{Role: "user", Content: userInputTrimmed})

		// [#2] Pętla rund narzędziowych z twardym limitem (zapętlony model nie kręci się w nieskończoność).
		stallNudges := 0 // [#36] licznik dopaleń anti-stall per zapytanie
		for round := 0; ; round++ {
			if round >= maxToolRounds {
				fmt.Printf("\n⛔ \033[1;33m[Limit rund]\033[0m Osiągnięto %d rund narzędziowych dla jednego zapytania — przerywam pętlę.\n\n", maxToolRounds)
				history = append(history, Message{Role: "system",
					Content: fmt.Sprintf("[LIMIT]: przerwano po %d rundach narzędziowych. Podsumuj dotychczasowe wyniki.", maxToolRounds)})
				break
			}
			history = trimHistory(history, historyCharBudget) // [#2] budżet kontekstu

			// [#15] streaming: treść płynie na żywo; prefiks przy PIERWSZYM tokenie.
			// [#25] Ollama <0.4 przy stream+tools NIE parsuje tool_calls — model wypisuje JSON intencji
			// jako TEKST. Buforujemy do pierwszego znaczącego znaku: '{'/'[' = prawdopodobne wywołanie
			// narzędzia -> NIE drukujemy na żywo (fallback-parser je przechwyci), inaczej streamujemy.
			printedPrefix := false
			holdBuffer := ""
			holding := true
			suppress := false
			resultMessage, err := brain.Think(history, func(delta string) {
				if suppress {
					return
				}
				if holding {
					holdBuffer += delta
					trimmed := strings.TrimLeft(holdBuffer, " \t\r\n`")
					if trimmed == "" || strings.HasPrefix("json", strings.ToLower(trimmed)) {
						return // za mało danych, żeby rozstrzygnąć (może być ```json)
					}
					if trimmed[0] == '{' || trimmed[0] == '[' {
						suppress = true // intencja narzędziowa — nie zaśmiecamy ekranu surowym JSON-em
						return
					}
					holding = false
					fmt.Print("🤖 \033[1;32mJanusz\033[0m > ")
					printedPrefix = true
					fmt.Print(holdBuffer)
					return
				}
				fmt.Print(delta)
			})
			if printedPrefix {
				fmt.Println()
			}
			if err != nil {
				// [#3] pokazujemy przyczynę (HTTP status/treść błędu Ollamy), nie generyczny komunikat
				fmt.Printf("\n❌ Błąd LLM: %v\n", err)
				break
			}

			callsToExecute := resultMessage.ToolCalls
			if len(callsToExecute) == 0 {
				var found bool
				var fallbackCalls []ToolCall
				fallbackCalls, found, resultMessage.Content = parseFallbackTools(resultMessage.Content)
				if found {
					callsToExecute = fallbackCalls
				}
			}

			if len(callsToExecute) == 0 {
				if resultMessage.Content != "" {
					// [#15] treść już wydrukowana na żywo przez onDelta — tylko odstęp + historia
					fmt.Println()
					history = append(history, resultMessage)
					// [#36] anti-stall: model po UDANYM narzędziu potrafi odpowiedzieć dosłownie
					// "Nie wiem / nie zweryfikowałem. Czy mogę kontynuować?" (papuguje frazę kanonu)
					// i stanąć. W AUTO zdegenerowana odpowiedź = dopal kontynuację sam (max 2 razy).
					if brain.CurrentMode == ModeAuto && stallNudges < 2 && isStallReply(resultMessage.Content) {
						stallNudges++
						history = append(history, Message{Role: "system",
							Content: fmt.Sprintf("[AUTO] Nie pytaj o zgodę i nie kończ frazą 'nie wiem'. Masz wyniki narzędzi w historii — WYKORZYSTAJ je i dokończ zadanie: %s", userInputTrimmed)})
						continue
					}
				}
				break
			}

			if len(resultMessage.ToolCalls) > 0 {
				history = append(history, resultMessage)
			} else {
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

				// [#4] Mutacje (git commit/push, zapis poza WorkRoot) wymagają potwierdzenia TAKŻE w AUTO.
				mustConfirm, reason := RequiresConfirmation(tool.Function.Name, tool.Function.Arguments)
				if brain.CurrentMode == ModeManual || mustConfirm {
					if mustConfirm && brain.CurrentMode == ModeAuto {
						fmt.Printf("\n🛡️  \033[1;33m[Guard AUTO]\033[0m %s — wymagane potwierdzenie mimo trybu AUTO.\n", reason)
					}
					// [#16] przy narzędziach zapisu pokazujemy diff zamiast surowego JSON-a
					if preview := RenderChangePreview(tool.Function.Name, tool.Function.Arguments); preview != "" {
						fmt.Println()
						fmt.Print(preview)
						fmt.Printf("⚠️  [Żądanie Autononii] narzędzie: \033[1;35m%s\033[0m\n", tool.Function.Name)
					} else {
						fmt.Printf("\n⚠️  [Żądanie Autononii] Janusz chce uruchomić narzędzie: \033[1;35m%s %s\033[0m\n", tool.Function.Name, string(tool.Function.Arguments))
					}
					approval, errApp := readInput("🤔 [ENTER/tak] zezwól, [cokolwiek innego] zablokuj: ")
					// [#27/#30] Zgoda = puste ENTER albo odpowiedź ZACZYNAJĄCA się od słowa twierdzącego
					// (realne przypadki: 'tak', 'potiwerdzam autonowię Janusza' — literówki włącznie, stąd prefiksy).
					// Ctrl+T na promptcie zgody przełącza w AUTO — wtedy też traktujemy jako zgodę.
					ans := strings.ToLower(strings.TrimSpace(approval))
					firstWord := ans
					if i := strings.IndexAny(ans, " \t"); i > 0 {
						firstWord = ans[:i]
					}
					affirmPrefixes := []string{"tak", "potw", "potiw", "zgod", "zgadz", "ok", "okej", "dawaj", "zezwal", "jedz", "jedź", "y", "yes", "t"}
					approved := errApp == nil && ans == ""
					if !approved && errApp == nil {
						for _, p := range affirmPrefixes {
							if strings.HasPrefix(firstWord, p) {
								approved = true
								break
							}
						}
					}
					if !approved && errApp == nil && brain.CurrentMode == ModeAuto {
						approved = true // operator przełączył w AUTO w trakcie pytania = intencja zgody
					}
					if !approved {
						fmt.Println("❌ \033[1;31m[Blokada] Wykonanie narzędzia przerwane przez operatora.\033[0m")
						// [#1] blokada operatora wraca kanałem tool (nie user) — spójny protokół
						history = append(history, Message{
							Role: "tool", Name: tool.Function.Name,
							Content: fmt.Sprintf("[OPERATOR BLOCK]: operator odmówił wykonania narzędzia '%s'.", tool.Function.Name),
						})
						continue
					}
				}

				fmt.Printf("⚙️  \033[35m[Autonomia Real-time]\033[0m Executing: %s %s\n", tool.Function.Name, string(tool.Function.Arguments))
				toolResult := executeTool(brain, tool.Function.Name, tool.Function.Arguments)

				// [#1] wynik narzędzia jako role:"tool" (format treningowy qwen; treść pliku przestaje
				// wchodzić kanałem operatora = zamknięcie wektora prompt-injection przez read_file)
				// [#33/#34] thread-keeper: cel doklejany do KAŻDEGO wyniku (realny przypadek: po udanym
				// read_file dużego pliku trim wyciął polecenie operatora z historii i model przywitał się
				// od zera). Przy błędzie — mocniejsza wersja z nakazem retry.
				if strings.HasPrefix(toolResult, "Błąd") || strings.HasPrefix(toolResult, "Odmowa") ||
					strings.HasPrefix(toolResult, "Nie znaleziono") || strings.HasPrefix(toolResult, "gh błąd") {
					toolResult += fmt.Sprintf("\n\n[ZADANIE W TOKU — NIE PORZUCAJ]: %s\nPopraw parametry i próbuj dalej.", userInputTrimmed)
				} else {
					toolResult += fmt.Sprintf("\n\n[AKTUALNE ZADANIE: %s — wykorzystaj powyższy wynik i kontynuuj BEZ pytania o zgodę]", userInputTrimmed)
				}
				history = append(history, Message{Role: "tool", Name: tool.Function.Name, Content: toolResult})
			}
		}

		SaveSession(history) // [#17] trwałość po każdej wymianie (best-effort)
	}
	return nil
}
