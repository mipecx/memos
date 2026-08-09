package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	inputMinHeight = 2
	inputMaxHeight = 8
)

func newInput() textarea.Model {
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	ta.Placeholder = placeholderDefault
	ta.SetHeight(inputMinHeight)
	ta.MaxHeight = inputMaxHeight
	ta.CharLimit = 0

	focused, blurred := textarea.DefaultStyles()
	plain := lipgloss.NewStyle()
	text := lipgloss.NewStyle().Foreground(lipgloss.Color("255"))
	placeholder := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	eob := lipgloss.NewStyle().Foreground(lipgloss.Color("238"))

	for _, s := range []*textarea.Style{&focused, &blurred} {
		s.Base = plain
		s.CursorLine = text
		s.CursorLineNumber = plain
		s.Text = text
		s.Placeholder = placeholder
		s.Prompt = plain
		s.LineNumber = plain
		s.EndOfBuffer = eob
	}
	ta.FocusedStyle = focused
	ta.BlurredStyle = blurred

	km := textarea.DefaultKeyMap
	km.InsertNewline = key.NewBinding(
		key.WithKeys("alt+enter", "ctrl+j"),
		key.WithHelp("alt+enter", "new line"),
	)
	ta.KeyMap = km
	ta.Focus()
	return ta
}

// isNewlineKey reports keys that should insert a line break instead of submitting.
func isNewlineKey(msg tea.KeyMsg) bool {
	if msg.Type == tea.KeyCtrlJ {
		return true
	}
	if msg.Type == tea.KeyEnter && msg.Alt {
		return true
	}
	if msg.Type == tea.KeyRunes && len(msg.Runes) == 1 && msg.Runes[0] == '\n' {
		return true
	}
	return false
}

func (m *Model) syncInputHeight() {
	lines := strings.Count(m.input.Value(), "\n") + 1
	if lines < inputMinHeight {
		lines = inputMinHeight
	}
	if lines > inputMaxHeight {
		lines = inputMaxHeight
	}
	m.input.SetHeight(lines)
}

func (m *Model) configureInputWidth(bubbleWidth int) {
	// Match outer lipgloss border + horizontal padding (see Model.View).
	w := bubbleWidth - 4
	if w < 10 {
		w = 10
	}
	m.input.SetWidth(w)
}
