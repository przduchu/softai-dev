package tui

// Zaawansowany edytor promptów (Bubble Tea) — Win/Linux/macOS.
// Multi-line, Unicode/PL, scroll, undo (textarea), draft autosave, $EDITOR.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type composeKeys struct {
	Submit key.Binding
	Cancel key.Binding
	Editor key.Binding
	Help   key.Binding
	Save   key.Binding
	Clear  key.Binding
}

func defaultComposeKeys() composeKeys {
	return composeKeys{
		Submit: key.NewBinding(key.WithKeys("ctrl+s", "ctrl+d"), key.WithHelp("ctrl+s", "wyślij do Janusza")),
		Cancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "anuluj")),
		Editor: key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "otwórz $EDITOR")),
		Help:   key.NewBinding(key.WithKeys("ctrl+h", "?"), key.WithHelp("?", "pomoc")),
		Save:   key.NewBinding(key.WithKeys("ctrl+w"), key.WithHelp("ctrl+w", "zapisz draft")),
		Clear:  key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("ctrl+l", "wyczyść")),
	}
}

func (k composeKeys) ShortHelp() []key.Binding {
	return []key.Binding{k.Submit, k.Cancel, k.Editor, k.Help}
}

func (k composeKeys) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Submit, k.Cancel, k.Editor},
		{k.Save, k.Clear, k.Help},
	}
}

type composeModel struct {
	ta         textarea.Model
	keys       composeKeys
	help       help.Model
	showHelp   bool
	title      string
	thread     string
	draftDir   string
	editorPath string // temp file for $EDITOR
	width      int
	height     int
	status     string
	result     string
	submit     bool
	cancel     bool
}

type editorDoneMsg struct {
	text string
	err  error
}

// RunCompose — fullscreen TUI; ok=true gdy operator wysłał tekst.
func RunCompose(initial, threadID, softAIRoot string) (text string, ok bool, err error) {
	draftDir := filepath.Join(SoftAIRootForTUI(softAIRoot), "drafts")
	_ = os.MkdirAll(draftDir, 0o755)

	if strings.TrimSpace(initial) == "" {
		if b, e := os.ReadFile(filepath.Join(draftDir, "current.md")); e == nil {
			initial = string(b)
		}
	}

	ti := textarea.New()
	ti.Placeholder = "Napisz prompt… (Unicode/PL OK). Ctrl+S wyślij · Esc anuluj · Ctrl+E edytor systemowy"
	ti.SetValue(initial)
	ti.Focus()
	ti.CharLimit = 0
	ti.ShowLineNumbers = true
	ti.Prompt = "│ "

	m := composeModel{
		ta:       ti,
		keys:     defaultComposeKeys(),
		help:     help.New(),
		title:    "SOFTAI COMPOSE",
		thread:   threadID,
		draftDir: draftDir,
		status:   "gotowy",
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		return "", false, err
	}
	out, okOut := final.(composeModel)
	if !okOut || out.cancel || !out.submit {
		return "", false, nil
	}
	text = strings.TrimSpace(out.result)
	if text == "" {
		return "", false, nil
	}
	_ = os.WriteFile(filepath.Join(draftDir, "last_sent.md"), []byte(text), 0o644)
	_ = os.Remove(filepath.Join(draftDir, "current.md"))
	return text, true, nil
}

func (m composeModel) Init() tea.Cmd {
	return textarea.Blink
}

func (m composeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		return m, nil

	case editorDoneMsg:
		if m.editorPath != "" {
			_ = os.Remove(m.editorPath)
			m.editorPath = ""
		}
		if msg.err != nil {
			m.status = "edytor: " + msg.err.Error()
			return m, nil
		}
		m.ta.SetValue(msg.text)
		m.status = "wczytano z $EDITOR"
		m.autosave()
		return m, nil

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, m.keys.Cancel):
			m.autosave()
			m.cancel = true
			return m, tea.Quit
		case key.Matches(msg, m.keys.Submit):
			m.result = m.ta.Value()
			m.submit = true
			return m, tea.Quit
		case key.Matches(msg, m.keys.Help):
			m.showHelp = !m.showHelp
			m.layout()
			return m, nil
		case key.Matches(msg, m.keys.Save):
			m.autosave()
			m.status = "draft zapisany → " + filepath.Join(m.draftDir, "current.md")
			return m, nil
		case key.Matches(msg, m.keys.Clear):
			m.ta.SetValue("")
			m.status = "wyczyszczono"
			return m, nil
		case key.Matches(msg, m.keys.Editor):
			m.autosave()
			cmd, path, label, err := m.prepExternalEditor()
			if err != nil {
				m.status = err.Error()
				return m, nil
			}
			m.editorPath = path
			m.status = "edytor: " + label
			return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
				b, readErr := os.ReadFile(path)
				if err != nil {
					return editorDoneMsg{err: err}
				}
				if readErr != nil {
					return editorDoneMsg{err: readErr}
				}
				return editorDoneMsg{text: string(b)}
			})
		}
	}

	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	return m, cmd
}

func (m *composeModel) layout() {
	header := 2
	footer := 3
	if m.showHelp {
		footer = 7
	}
	h := m.height - header - footer
	if h < 5 {
		h = 5
	}
	w := m.width - 4
	if w < 20 {
		w = 20
	}
	m.ta.SetWidth(w)
	m.ta.SetHeight(h)
}

func (m *composeModel) autosave() {
	if m.draftDir == "" {
		return
	}
	_ = os.WriteFile(filepath.Join(m.draftDir, "current.md"), []byte(m.ta.Value()), 0o644)
}

func (m composeModel) prepExternalEditor() (*exec.Cmd, string, string, error) {
	f, err := os.CreateTemp("", "softai-compose-*.md")
	if err != nil {
		return nil, "", "", err
	}
	path := f.Name()
	if _, err := f.WriteString(m.ta.Value()); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, "", "", err
	}
	_ = f.Close()
	cmd, label := editorCommand(path)
	return cmd, path, label, nil
}

func (m composeModel) View() string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	metaStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	border := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")).Padding(0, 1)

	lines := strings.Count(m.ta.Value(), "\n") + 1
	runes := len([]rune(m.ta.Value()))
	header := titleStyle.Render(m.title) + "  " +
		metaStyle.Render(fmt.Sprintf("wątek=%s  %d linii · %d znaków · %s", m.thread, lines, runes, time.Now().Format("15:04:05")))

	body := border.Render(m.ta.View())
	helpView := metaStyle.Render("ctrl+s wyślij · esc anuluj · ctrl+e $EDITOR · ctrl+w draft · ? pomoc · scroll myszą/trackpadem")
	if m.showHelp {
		helpView = m.help.View(m.keys)
	}
	status := statusStyle.Render("● " + m.status)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, status, helpView)
}

func editorCommand(path string) (*exec.Cmd, string) {
	for _, k := range []string{"VISUAL", "EDITOR"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			fields := strings.Fields(v)
			if len(fields) == 0 {
				continue
			}
			args := append(append([]string{}, fields[1:]...), path)
			return exec.Command(fields[0], args...), strings.Join(fields, " ")
		}
	}
	bin := "vi"
	if runtime.GOOS == "windows" {
		bin = "notepad"
	} else {
		for _, c := range []string{"nvim", "vim", "nano", "vi"} {
			if _, err := exec.LookPath(c); err == nil {
				bin = c
				break
			}
		}
	}
	return exec.Command(bin, path), bin
}

// SoftAIRootForTUI — ścieżka draftów.
func SoftAIRootForTUI(root string) string {
	if strings.TrimSpace(root) != "" {
		return root
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".softai"
	}
	return filepath.Join(home, ".softai")
}
