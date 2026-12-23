package tui

// Przeglądarka historii sesji — scroll od początku do końca (Win/Linux/macOS).

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// HistoryLine — jedna wiadomość do wyświetlenia.
type HistoryLine struct {
	Role    string
	Name    string
	Content string
}

type historyKeys struct {
	Quit   key.Binding
	Top    key.Binding
	Bottom key.Binding
	Search key.Binding
	Next   key.Binding
	Help   key.Binding
}

func defaultHistoryKeys() historyKeys {
	return historyKeys{
		Quit:   key.NewBinding(key.WithKeys("q", "esc"), key.WithHelp("q/esc", "wyjście")),
		Top:    key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "początek")),
		Bottom: key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "koniec")),
		Search: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "szukaj")),
		Next:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "następne trafienie")),
		Help:   key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "pomoc")),
	}
}

type historyModel struct {
	vp        viewport.Model
	keys      historyKeys
	raw       string
	lines     []string
	title     string
	thread    string
	ready     bool
	searching bool
	search    textinput.Model
	matches   []int
	matchIdx  int
	status    string
	width     int
	height    int
}

// RunHistory — fullscreen scroll historii rozmowy.
func RunHistory(lines []HistoryLine, threadID string) error {
	content := renderHistoryContent(lines)
	m := historyModel{
		keys:   defaultHistoryKeys(),
		raw:    content,
		lines:  strings.Split(content, "\n"),
		title:  "SOFTAI HISTORY",
		thread: threadID,
		status: "↑↓ / pgup/pgdn · g początek · G koniec · / szukaj · q wyjście",
	}
	m.search = textinput.New()
	m.search.Placeholder = "szukaj w historii…"
	m.search.CharLimit = 120

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func renderHistoryContent(lines []HistoryLine) string {
	if len(lines) == 0 {
		return "(pusta historia sesji)"
	}
	var b strings.Builder
	roleStyle := map[string]lipgloss.Style{
		"user":      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")),
		"assistant": lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")),
		"tool":      lipgloss.NewStyle().Foreground(lipgloss.Color("178")),
		"system":    lipgloss.NewStyle().Foreground(lipgloss.Color("244")),
	}
	for i, ln := range lines {
		role := ln.Role
		if role == "" {
			role = "?"
		}
		st, ok := roleStyle[role]
		if !ok {
			st = lipgloss.NewStyle().Bold(true)
		}
		label := role
		if ln.Name != "" {
			label = role + ":" + ln.Name
		}
		b.WriteString(st.Render(fmt.Sprintf("── %d · %s ", i+1, label)))
		b.WriteString("\n")
		body := strings.TrimSpace(ln.Content)
		if body == "" {
			body = "(pusto)"
		}
		// cap bardzo długich tool dumps w widoku
		runes := []rune(body)
		if len(runes) > 8000 {
			body = string(runes[:8000]) + "\n… [obcięto w widoku]"
		}
		b.WriteString(body)
		b.WriteString("\n\n")
	}
	return b.String()
}

func (m historyModel) Init() tea.Cmd { return nil }

func (m historyModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		header := 3
		footer := 2
		if !m.ready {
			m.vp = viewport.New(msg.Width, msg.Height-header-footer)
			m.vp.SetContent(m.raw)
			m.ready = true
		} else {
			m.vp.Width = msg.Width
			m.vp.Height = msg.Height - header - footer
		}
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			switch msg.String() {
			case "esc":
				m.searching = false
				m.search.Blur()
				m.status = "szukanie anulowane"
				return m, nil
			case "enter":
				m.searching = false
				m.search.Blur()
				m.findMatches(m.search.Value())
				if len(m.matches) == 0 {
					m.status = "brak trafień"
				} else {
					m.matchIdx = 0
					m.jumpToMatch()
					m.status = fmt.Sprintf("trafienie 1/%d", len(m.matches))
				}
				return m, nil
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			return m, cmd
		}

		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Top):
			m.vp.GotoTop()
			m.status = "początek sesji"
			return m, nil
		case key.Matches(msg, m.keys.Bottom):
			m.vp.GotoBottom()
			m.status = "koniec sesji"
			return m, nil
		case key.Matches(msg, m.keys.Search):
			m.searching = true
			m.search.SetValue("")
			m.search.Focus()
			m.status = "wpisz frazę i Enter"
			return m, textinput.Blink
		case key.Matches(msg, m.keys.Next):
			if len(m.matches) == 0 {
				m.status = "najpierw / szukaj"
				return m, nil
			}
			m.matchIdx = (m.matchIdx + 1) % len(m.matches)
			m.jumpToMatch()
			m.status = fmt.Sprintf("trafienie %d/%d", m.matchIdx+1, len(m.matches))
			return m, nil
		case key.Matches(msg, m.keys.Help):
			m.status = "↑↓ scroll · g/G · / szukaj · n następne · q wyjście"
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

func (m *historyModel) findMatches(q string) {
	m.matches = nil
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return
	}
	for i, line := range m.lines {
		if strings.Contains(strings.ToLower(line), q) {
			m.matches = append(m.matches, i)
		}
	}
}

func (m *historyModel) jumpToMatch() {
	if len(m.matches) == 0 {
		return
	}
	line := m.matches[m.matchIdx]
	// viewport Y offset ≈ line (przy wrap może być niedokładne — wystarczy)
	m.vp.SetYOffset(line)
}

func (m historyModel) View() string {
	if !m.ready {
		return "ładowanie…"
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render(m.title)
	meta := lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(
		fmt.Sprintf("  wątek=%s  %d%%  ", m.thread, int(m.vp.ScrollPercent()*100)))
	header := title + meta
	footer := lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render(m.status)
	if m.searching {
		footer = "szukaj: " + m.search.View()
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, m.vp.View(), footer)
}
