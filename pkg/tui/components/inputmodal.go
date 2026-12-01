package components

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/nikbrunner/lazyjira/pkg/tui/keyname"
	"github.com/nikbrunner/lazyjira/pkg/tui/theme"
)

// InputConfirmedMsg is sent when the user presses Enter in the input modal
type InputConfirmedMsg struct{ Text string }

// InputCancelledMsg is sent when the user presses Esc
type InputCancelledMsg struct{}

// InputModal is a single-line text input popup
type InputModal struct {
	title   string
	text    []rune
	cursor  int
	visible bool
	width   int
	height  int
}

func NewInputModal() InputModal {
	return InputModal{}
}

// Show opens the input modal with a title and pre-filled text
func (m *InputModal) Show(title, prefill string) {
	m.title = title
	m.text = []rune(prefill)
	m.cursor = len(m.text)
	m.visible = true
}

func (m *InputModal) Hide()           { m.visible = false }
func (m *InputModal) IsVisible() bool { return m.visible }
func (m *InputModal) SetSize(w, h int) {
	m.width = w
	m.height = h
}

func (m *InputModal) Update(msg tea.Msg) (InputModal, tea.Cmd) {
	if !m.visible {
		return *m, nil
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.handleTextInput(msg)
	case tea.PasteMsg:
		m.insert([]rune(msg.Content))
	}
	return *m, nil
}

func (m *InputModal) handleTextInput(msg tea.KeyPressMsg) (InputModal, tea.Cmd) {
	msg = keyname.WithoutAlt(msg)
	switch keyname.Of(msg) {
	case keyEnter:
		m.visible = false
		text := string(m.text)
		return *m, func() tea.Msg { return InputConfirmedMsg{Text: text} }
	case keyEsc:
		m.visible = false
		return *m, func() tea.Msg { return InputCancelledMsg{} }
	case keyBackspace:
		if m.cursor > 0 {
			m.text = append(m.text[:m.cursor-1], m.text[m.cursor:]...)
			m.cursor--
		}
	case "delete":
		if m.cursor < len(m.text) {
			m.text = append(m.text[:m.cursor], m.text[m.cursor+1:]...)
		}
	case "left":
		if m.cursor > 0 {
			m.cursor--
		}
	case "right":
		if m.cursor < len(m.text) {
			m.cursor++
		}
	case "home", "ctrl+a":
		m.cursor = 0
	case "end", "ctrl+e":
		m.cursor = len(m.text)
	case keyCtrlU:
		m.text = m.text[m.cursor:]
		m.cursor = 0
	case KeyCtrlK:
		m.text = m.text[:m.cursor]
	default:
		m.insert([]rune(keyname.Text(msg)))
	}
	return *m, nil
}

func (m *InputModal) insert(runes []rune) {
	newText := make([]rune, 0, len(m.text)+len(runes))
	newText = append(newText, m.text[:m.cursor]...)
	newText = append(newText, runes...)
	newText = append(newText, m.text[m.cursor:]...)
	m.text = newText
	m.cursor += len(runes)
}

func (m *InputModal) View() string {
	if !m.visible {
		return ""
	}

	contentW := min(max(m.width*6/10, 30), m.width-4)
	innerW := contentW - 2

	cursorStyle := lipgloss.NewStyle().Foreground(theme.ColorCyan)
	allRunes := append([]rune{' '}, m.text...)
	cursorPos := m.cursor + 1

	type wrappedLine struct {
		runes []rune
		start int
	}
	var wrapped []wrappedLine
	off := 0
	for off < len(allRunes) {
		cut := 0
		w := 0
		for i := off; i < len(allRunes); i++ {
			rw := lipgloss.Width(string(allRunes[i]))
			if w+rw > innerW {
				break
			}
			w += rw
			cut = i + 1
		}
		if cut <= off {
			cut = off + 1
		}
		wrapped = append(wrapped, wrappedLine{runes: allRunes[off:cut], start: off})
		off = cut
	}
	if len(wrapped) == 0 {
		wrapped = append(wrapped, wrappedLine{})
	}

	var lines []string
	cursorPlaced := false
	for _, wl := range wrapped {
		lineEnd := wl.start + len(wl.runes)
		lineW := lipgloss.Width(string(wl.runes))

		if !cursorPlaced && (cursorPos < lineEnd || (cursorPos == lineEnd && cursorPos >= len(allRunes))) {
			col := cursorPos - wl.start
			switch {
			case col >= len(wl.runes) && lineW >= innerW:
				lines = append(lines, string(wl.runes))
				lines = append(lines, cursorStyle.Render("█")+strings.Repeat(" ", innerW-1))
			case col >= len(wl.runes):
				rendered := string(wl.runes) + cursorStyle.Render("█")
				if w := lipgloss.Width(rendered); w < innerW {
					rendered += strings.Repeat(" ", innerW-w)
				}
				lines = append(lines, rendered)
			default:
				before := string(wl.runes[:col])
				at := string(wl.runes[col : col+1])
				after := string(wl.runes[col+1:])
				rendered := before + cursorStyle.Render(at) + after
				if w := lipgloss.Width(rendered); w < innerW {
					rendered += strings.Repeat(" ", innerW-w)
				}
				lines = append(lines, rendered)
			}
			cursorPlaced = true
		} else {
			line := string(wl.runes)
			if w := lipgloss.Width(line); w < innerW {
				line += strings.Repeat(" ", innerW-w)
			}
			lines = append(lines, line)
		}
	}

	body := strings.Join(lines, "\n")

	return RenderPanelFull(m.title, "", body, contentW, len(lines), true, nil)
}

// Intercept handles a message if the modal is visible
func (m *InputModal) Intercept(msg tea.Msg) (tea.Cmd, bool) {
	if !m.visible {
		return nil, false
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		updated, cmd := m.Update(msg)
		*m = updated
		return cmd, true
	}
	return nil, false
}

// Render draws the input modal centered on bg
func (m *InputModal) Render(bg string, w, h int) string {
	if !m.visible {
		return bg
	}
	return centerOverlay(bg, m.View(), w, h)
}
