package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chzyer/readline"
)

// [#2] Limity pętli agentycznej: max rund narzędziowych na jedno zapytanie + budżet znaków historii
// (ochrona przed zapętlonym modelem i przepełnieniem okna kontekstu).
// isStallReply — [#36] zdegenerowana odpowiedź kończąca turę mimo dostępnych wyników narzędzi:
// krótkie papugowanie frazy kanonu ("Nie wiem / nie zweryfikowałem") lub pytanie o zgodę w AUTO.
func isStallReply(content string) bool {
	c := strings.ToLower(strings.TrimSpace(content))
	// Pytanie o zgodę / ofertę wyboru w AUTO = stall (niezależnie od długości).
	// Realny case: po udanym find+list model pyta „Czy chciałbyś, żebym wykonał głębszy skan?”.
	askMarkers := []string{
		"czy mogę kontynuować", "czy chciałbyś", "czy chcialbys", "czy chcesz",
		"czy mam ", "czy mam wykonać", "czy powinienem", "mam kontynuować",
		"do you want", "would you like", "should i ", "shall i ",
	}
	for _, m := range askMarkers {
		if strings.Contains(c, m) {
			return true
		}
	}
	// Końcówka pytająca po ofercie działania („…głębszy skan?”) w AUTO = stall.
	trimmed := strings.TrimRight(c, " \t\n")
	if strings.HasSuffix(trimmed, "?") {
		for _, m := range []string{"skan", "kontynu", "spróbuj", "wykonać", "otworzyć", "przeczytać", "continue", "scan", "proceed"} {
			if strings.Contains(trimmed, m) {
				return true
			}
		}
	}
	// [#37] Deklaracja przyszłego działania bez wywołania narzędzia — model kończy turę obietnicą.
	for _, tail := range []string{
		"zaczynam.", "zaczynam od", "przechodzę do", "przystępuję do",
		"wykonam następujące kroki", "teraz otwieram", "teraz przeczytam",
		"let me ", "i will now", "i'll now",
	} {
		if idx := strings.LastIndex(c, tail); idx >= 0 && len(c)-idx < 160 {
			return true
		}
	}
	if len([]rune(c)) > 160 {
		return false
	}
	return strings.Contains(c, "nie mogę kontynuować") ||
		(strings.Contains(c, "nie wiem") && strings.Contains(c, "nie zweryfikowałem"))
}

const (
	maxToolRounds      = 100 // domyślny budżet rund tool/query (analizy + pamięć); /budget lub agent.round_budget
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
	th := CurrentThreadID
	if th == "" {
		th = "default"
	}
	switch mode {
	case ModeAuto:
		return fmt.Sprintf("🤖 [\033[1;31mAUTO 🔥\033[0m|\033[1;34m%s\033[0m] 👤 \033[1;36mTy\033[0m > ", th)
	case ModeTrusted:
		return fmt.Sprintf("🤝 [\033[1;33mTRUSTED\033[0m|\033[1;34m%s\033[0m] 👤 \033[1;36mTy\033[0m > ", th)
	case ModeFull:
		return fmt.Sprintf("⚡ [\033[1;35mFULL ⚠\033[0m|\033[1;34m%s\033[0m] 👤 \033[1;36mTy\033[0m > ", th)
	default:
		return fmt.Sprintf("⚙️  [\033[1;32mMANUAL\033[0m|\033[1;34m%s\033[0m] 👤 \033[1;36mTy\033[0m > ", th)
	}
}

// SimpleInput — [#33/#28] tryb prostego wejścia (config ui.simple_input=1): czysty stdin zamiast
// readline. Zero przerysowań promptu przy wklejaniu/zawijaniu długich linii (bug #28), pełna
// przewidywalność wpisywania. Kosztem: brak strzałek/historii/Ctrl+T (jest /mode auto).
var SimpleInput bool

// IdleStudyS — [#37] po ilu sekundach bezczynności odpala się cykl samo-nauki (0 = wyłączone,
// config agent.idle_study_s). "Ciągła nauka to ciągła aktywność" (operator 2026-07-13): zamiast
// wisieć na promptcie, Janusz w wolnym czasie czyta kolejne pliki projektu i zapisuje FAKTY do
// pamięci (save_memory) — wiedza rośnie między zadaniami. Działa z redis_listen+simple_input.
var IdleStudyS int

// IdleStudyPrompt — zadanie tiku nauki (nadpisywalne configiem agent.idle_task).
var IdleStudyPrompt = "[NAUKA W TLE] Wybierz JEDEN plik projektu, którego jeszcze nie znasz " +
	"(recall_memory najpierw sprawdź co już umiesz; potem glob_files/list_directory), przeczytaj go " +
	"read_file i zapisz save_memory 2-3 KONKRETNE fakty (nazwa=slug pliku). Jeden plik na cykl, potem STOP."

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
			HistoryFile:     filepath.Join(os.TempDir(), "janusz_cli_history.tmp"),
			InterruptPrompt: "^C",
			EOFPrompt:       "exit",
		})
		if err != nil {
			return err
		}
		defer rl.Close()

		rl.Config.SetListener(func(line []rune, pos int, key rune) (newLine []rune, newPos int, ok bool) {
			if key == 20 { // Ctrl+T — cykl manual → auto → trusted → full → manual
				brain.CurrentMode = brain.CurrentMode.NextMode()
				fmt.Printf("\n🔄 \033[1m[Mode Switch]\033[0m %s — %s\n", brain.CurrentMode.Label(), brain.CurrentMode.Describe())
				rl.SetPrompt(getPromptPrefix(brain.CurrentMode))
				rl.Refresh()
				return line, pos, true
			}
			return line, pos, false
		})
	}

	// [#37] Reaktywność: gdy ChatFeed aktywny (agent.redis_listen=1 + simple_input), stdin czyta
	// dedykowana goroutine, a główny prompt SELECT-uje między operatorem, agent:chat i tikiem
	// bezczynności (ciągła nauka — dyrektywa operatora: "ciągła nauka to ciągła aktywność").
	type inLine struct {
		s   string
		err error
	}
	sessionDone := make(chan struct{})
	var chStdin chan inLine
	if SimpleInput && ChatFeed != nil {
		chStdin = make(chan inLine, 1)
		go func() {
			for {
				line, e := stdin.ReadString('\n')
				select {
				case chStdin <- inLine{strings.TrimRight(line, "\r\n"), e}:
				case <-sessionDone:
					return
				}
				if e != nil {
					return
				}
				select {
				case <-sessionDone:
					return
				default:
				}
			}
		}()
	}
	defer close(sessionDone)

	// readInput — wspólna ścieżka wejścia (główny prompt I potwierdzenia narzędzi) dla obu trybów.
	readInput := func(prompt string) (string, error) {
		if SimpleInput {
			fmt.Print(prompt)
			if chStdin != nil {
				l := <-chStdin // potwierdzenia narzędzi: TYLKO stdin (agent:chat nie zatwierdza mutacji!)
				return l.s, l.err
			}
			line, e := stdin.ReadString('\n')
			return strings.TrimRight(line, "\r\n"), e
		}
		if prompt != "" {
			rl.SetPrompt(prompt)
			defer func() { rl.SetPrompt(getPromptPrefix(brain.CurrentMode)) }()
		}
		return rl.Readline()
	}

	// readMainInput — wejście GŁÓWNEGO promptu: operator | agent:chat | tik nauki (IdleStudyS>0).
	readMainInput := func() (string, error) {
		if chStdin == nil {
			return readInput(getPromptPrefix(brain.CurrentMode))
		}
		fmt.Print(getPromptPrefix(brain.CurrentMode))
		var idleC <-chan time.Time
		if IdleStudyS > 0 {
			idleC = time.After(time.Duration(IdleStudyS) * time.Second)
		}
		for {
			select {
			case l := <-chStdin:
				return l.s, l.err
			case msg := <-ChatFeed:
				fmt.Printf("\n📨 [agent:chat] %s: %s\n", msg.Sender, msg.Text)
				if brain.CurrentMode.IsAutonomous() && msg.ToUs {
					// [#37] zlecenie z roju przetwarzane jak polecenie — ale jako DANE od agenta,
					// z tożsamością nadawcy (kanon §8: mutacje nadal za potwierdzeniem operatora).
					return fmt.Sprintf("[WIADOMOŚĆ OD AGENTA %s przez agent:chat — obsłuż zgodnie z kanonem]: %s",
						msg.Sender, msg.Text), nil
				}
				fmt.Print(getPromptPrefix(brain.CurrentMode)) // MANUAL/nie-do-nas: tylko podgląd
			case <-idleC:
				fmt.Println("\n📚 [nauka w tle] bezczynność — cykl samo-nauki")
				return IdleStudyPrompt, nil
			}
		}
	}

	for {
		userInput, err := readMainInput()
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

		if strings.HasPrefix(userInputTrimmed, "/mode") {
			arg := strings.TrimSpace(strings.TrimPrefix(userInputTrimmed, "/mode"))
			if arg == "" || arg == "?" || arg == "help" {
				fmt.Printf("Poziomy autonomii (aktualny: %s):\n", brain.CurrentMode.Label())
				fmt.Println("  /mode manual  — każde narzędzie za potwierdzeniem")
				fmt.Println("  /mode auto    — Guard: git/github + zapis poza sandboxem")
				fmt.Println("  /mode trusted — zapis wszędzie OK; git/github nadal pytają")
				fmt.Println("  /mode full    — ZERO pytań (także git/github)")
				continue
			}
			if m, ok := ParseMode(arg); ok {
				brain.CurrentMode = m
				fmt.Printf("🔄 Tryb: \033[1m%s\033[0m — %s\n", m.Label(), m.Describe())
			} else {
				fmt.Println("❌ Nieznany tryb. Dostępne: /mode manual | auto | trusted | full  (lub /mode ?)")
			}
			if rl != nil {
				rl.SetPrompt(getPromptPrefix(brain.CurrentMode))
				rl.Refresh()
			}
			continue
		}

		// C5 — komendy interakcji z modelem / sesją (/compose może wstrzyknąć prompt)
		if handled, newHist, inject := handleSlashCommand(brain, &history, userInputTrimmed); handled {
			if newHist != nil {
				history = newHist
			}
			if inject != "" {
				userInputTrimmed = inject
				// spadamy do normalnej ścieżki LLM (bez continue)
			} else {
				if rl != nil {
					rl.SetPrompt(getPromptPrefix(brain.CurrentMode))
					rl.Refresh()
				}
				continue
			}
		}

		if userInputTrimmed == "exit" || userInputTrimmed == "quit" {
			SaveSession(history)
			fmt.Println("👋 Sesja zakończona — wracam do terminala.")
			break
		}

		history = append(history, Message{Role: "user", Content: userInputTrimmed})

		// [#2] Pętla rund narzędziowych z twardym limitem (zapętlony model nie kręci się w nieskończoność).
		stallNudges := 0 // [#36] licznik dopaleń anti-stall per zapytanie
		toolLog := []string{} // anti-loop: sygnatury tooli w całej turze operatora
		allSkipStreak := 0    // rundy, w których WSZYSTKIE tool call zostały pominięte
		roundLimit := maxToolRounds
		if brain.RoundBudget > 0 {
			roundLimit = brain.RoundBudget
		}
		for round := 0; ; round++ {
			if round >= roundLimit {
				fmt.Printf("\n⛔ \033[1;33m[Limit rund]\033[0m Osiągnięto %d rund narzędziowych dla jednego zapytania — przerywam pętlę.\n\n", roundLimit)
				history = append(history, Message{Role: "system",
					Content: fmt.Sprintf("[LIMIT]: przerwano po %d rundach narzędziowych. Podsumuj dotychczasowe wyniki.", roundLimit)})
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

			if brain.ShowThink {
				fmt.Print("🤔 \033[1;30m[Janusz analizuje kontekst...]\033[0m\r")
			}

			var onDelta func(string)
			if brain.ShowThink {
				onDelta = func(delta string) {
					if !printedPrefix {
						fmt.Print("\033[K")
					}
					if suppress {
						return
					}
					if holding {
						holdBuffer += delta
						trimmed := strings.TrimLeft(holdBuffer, " \t\r\n`")
						if trimmed == "" || strings.HasPrefix("json", strings.ToLower(trimmed)) {
							return
						}
						if trimmed[0] == '{' || trimmed[0] == '[' {
							suppress = true
							return
						}
						holding = false
						fmt.Print("🤖 \033[1;32mJanusz\033[0m > ")
						printedPrefix = true
						fmt.Print(holdBuffer)
						return
					}
					fmt.Print(delta)
				}
			}

			resultMessage, err := brain.Think(history, onDelta)
			if brain.ShowThink {
				if !printedPrefix {
					fmt.Print("\033[K")
				} else {
					fmt.Println()
				}
			}
			if err != nil {
				// Wieloliniowy komunikat z classifyOllama* — bez mylącego „Błąd LLM”.
				fmt.Printf("\n❌ %v\n", err)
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
					// [#15] przy ShowThink treść już na ekranie; przy /think off — drukuj teraz
					if !brain.ShowThink || !printedPrefix {
						fmt.Print("🤖 \033[1;32mJanusz\033[0m > ")
						fmt.Println(resultMessage.Content)
					} else {
						fmt.Println()
					}
					history = append(history, resultMessage)
					// [#36] anti-stall: model po UDANYM narzędziu potrafi odpowiedzieć dosłownie
					// "Nie wiem / nie zweryfikowałem. Czy mogę kontynuować?" (papuguje frazę kanonu)
					// i stanąć. W AUTO zdegenerowana odpowiedź = dopal kontynuację sam (max 2 razy).
					if brain.CurrentMode.IsAutonomous() && stallNudges < 2 && isStallReply(resultMessage.Content) {
						stallNudges++
						history = append(history, Message{Role: "system",
							Content: fmt.Sprintf("[AUTO] STOP — nie pytaj operatora („czy chcesz/chciałbyś”). Wywołaj KOLEJNE narzędzie (read_file/list_directory) albo podaj WYNIK po polsku. Zadanie: %s", userInputTrimmed)})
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

			executedTools := 0
			skippedTools := 0
			for _, tool := range callsToExecute {
				// Aliasy argumentów (model 7B/14B: dir/query zamiast search_phrase, file zamiast path…).
				tool.Function.Arguments = normalizeToolArgsJSON(tool.Function.Name, tool.Function.Arguments)
				var args map[string]string
				_ = json.Unmarshal(tool.Function.Arguments, &args)
				if path, ok := args["path"]; ok {
					if strings.HasPrefix(path, "documents/") || strings.HasPrefix(path, "./documents/") {
						// Prefiks documents/ → agent.documents_root (domyślnie $HOME/Documents).
						rest := strings.TrimPrefix(path, "./")
						rest = strings.TrimPrefix(rest, "documents/")
						fixedPath := filepath.Join(DocumentsRoot, rest)
						args["path"] = fixedPath
						newArgsBytes, _ := json.Marshal(args)
						tool.Function.Arguments = json.RawMessage(newArgsBytes)
					}
				}

				if skip, msg, newLog := shouldSkipRepeatedTool(tool.Function.Name, tool.Function.Arguments, toolLog); skip {
					skippedTools++
					fmt.Printf("🛑 \033[33m[Anti-loop]\033[0m pominięto powtórkę: %s\n", tool.Function.Name)
					history = append(history, Message{Role: "tool", Name: tool.Function.Name, Content: msg +
						fmt.Sprintf("\n\n[AKTUALNE ZADANIE: %s — kontynuuj BEZ powtórek skanu]", userInputTrimmed)})
					toolLog = newLog
					continue
				} else {
					toolLog = newLog
				}

				// Odrzuć oczywiste placeholdery ZANIM Guard zapyta (7B: github_write repo=user/repo).
				if tool.Function.Name == "github_write" || tool.Function.Name == "github_issues" {
					preArgs := normalizeToolArgs(tool.Function.Name, coerceArgsMap(tool.Function.Arguments))
					if repo := strings.TrimSpace(preArgs["repo"]); repo != "" && !validRepo(repo) {
						msg := fmt.Sprintf(
							"Odmowa: repo %q wygląda na placeholder. Użyj prawdziwego owner/nazwa (np. z `git remote -v`). "+
								"Lokalne branch/merge/push → execute_git_command, nie github_write.",
							repo)
						fmt.Printf("🛑 \033[33m[Guard]\033[0m %s\n", msg)
						history = append(history, Message{Role: "tool", Name: tool.Function.Name, Content: msg})
						continue
					}
				}

				// [#4] Guard wg poziomu: MANUAL wszystko; AUTO git+poza sandbox; TRUSTED tylko git; FULL nic.
				mustConfirm, reason := RequiresConfirmation(brain.CurrentMode, tool.Function.Name, tool.Function.Arguments)
				approved := false
				if mustConfirm {
					if brain.CurrentMode.IsAutonomous() {
						fmt.Printf("\n🛡️  \033[1;33m[Guard %s]\033[0m %s — wymagane potwierdzenie.\n", brain.CurrentMode.Label(), reason)
					}
					// [#16] przy narzędziach zapisu pokazujemy diff zamiast surowego JSON-a
					if preview := RenderChangePreview(tool.Function.Name, tool.Function.Arguments); preview != "" {
						fmt.Println()
						fmt.Print(preview)
						fmt.Printf("⚠️  [Żądanie Autonomii] narzędzie: \033[1;35m%s\033[0m\n", tool.Function.Name)
					} else {
						fmt.Printf("\n⚠️  [Żądanie Autonomii] Janusz chce uruchomić narzędzie: \033[1;35m%s %s\033[0m\n", tool.Function.Name, string(tool.Function.Arguments))
					}
					approval, errApp := readInput("🤔 [ENTER/tak] zezwól, [cokolwiek innego] zablokuj: ")
					// [#27/#30] Zgoda = puste ENTER albo odpowiedź ZACZYNAJĄCA się od słowa twierdzącego.
					// Odmowa NIGDY nie jest nadpisywana trybem autonomicznym.
					ans := strings.ToLower(strings.TrimSpace(approval))
					firstWord := ans
					if i := strings.IndexAny(ans, " \t"); i > 0 {
						firstWord = ans[:i]
					}
					affirmPrefixes := []string{"tak", "potw", "potiw", "zgod", "zgadz", "ok", "okej", "dawaj", "zezwal", "jedz", "jedź", "y", "yes", "t"}
					approved = errApp == nil && ans == ""
					if !approved && errApp == nil {
						for _, p := range affirmPrefixes {
							if strings.HasPrefix(firstWord, p) {
								approved = true
								break
							}
						}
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
				} else {
					approved = true
				}

				executedTools++
				fmt.Printf("⚙️  \033[35m[Autonomia Real-time]\033[0m Executing: %s %s\n", tool.Function.Name, string(tool.Function.Arguments))
				toolResult := executeTool(brain, tool.Function.Name, tool.Function.Arguments, approved)
				if tool.Function.Name == "save_memory" && !strings.HasPrefix(toolResult, "Błąd") {
					history = ApplyThreadToBrainHistory(brain, history)
				}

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

			// Runda bez realnego toola: NIE pozwól modelowi „domyślić się sukcesu” (7B kłamie o branch/PR).
			if executedTools == 0 && skippedTools > 0 {
				allSkipStreak++
				fmt.Printf("🛑 \033[33m[Anti-loop]\033[0m runda bez postępu (%d skip) — wymuszam uczciwe podsumowanie.\n", skippedTools)
				history = append(history, Message{Role: "system", Content: fmt.Sprintf(
					"[STOP NARZĘDZI — BRAK POSTĘPU] Ostatnia runda: %d pominiętych tooli, 0 wykonanych. "+
						"NIE wywołuj narzędzi. ZAKAZ: nie twierdź, że zrobiłeś git/branch/merge/push/PR/zapis plików, "+
						"jeśli nie ma tego w wynikach tool (role=tool) w tej turze. Napisz po POLSKU: (1) czego NIE udało się zrobić, "+
						"(2) co wiesz na pewno z poprzednich wyników tool, (3) jeden następny krok. Zadanie: %s",
					skippedTools, userInputTrimmed)})
				tmpTools := brain.Tools
				brain.Tools = nil
				finalMsg, ferr := brain.Think(history, nil)
				brain.Tools = tmpTools
				if ferr != nil {
					fmt.Printf("\n❌ %v\n", ferr)
					break
				}
				if strings.TrimSpace(finalMsg.Content) != "" {
					fmt.Print("🤖 \033[1;32mJanusz\033[0m > ")
					fmt.Println(finalMsg.Content)
					history = append(history, finalMsg)
				} else {
					fmt.Println("🤖 \033[1;32mJanusz\033[0m > Brak postępu narzędzi — nic nie zostało wykonane. Spróbuj /model qwen2.5-coder:14b albo /thread new i jaśniejsze polecenie.")
				}
				break
			}
			allSkipStreak = 0
		}

		// Po każdym prompcie operatora — SaveSession najpierw pisze wątek (~/.softai), potem last.json.
		SaveSession(history)
	}
	return nil
}
