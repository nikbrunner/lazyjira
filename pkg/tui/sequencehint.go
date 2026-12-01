package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nikbrunner/lazyjira/pkg/tui/components"
	"github.com/nikbrunner/lazyjira/pkg/tui/theme"
)

// sequenceHints lists the keys that complete a key sequence starting with
// prefix in the focused context, each with its action label up to the first
// comma. The popup shows exactly these, and a prefix is held only when it has
// some. The help screen offers navigation sequences only.
func (a *App) sequenceHints(prefix string) []Binding {
	bindings := a.ContextBindings()
	if a.showHelp {
		bindings = boundOnly(a.navBindings())
	}
	var hints []Binding
	for _, b := range bindings {
		rest, ok := strings.CutPrefix(b.Key, prefix)
		if !ok || rest == "" {
			continue
		}
		label, _, _ := strings.Cut(b.Description, ",")
		hints = append(hints, Binding{Key: rest, Description: label})
	}
	return hints
}

// renderSequenceHint draws the completions of the pending key sequence at the
// bottom right, above the bottom bar.
func (a *App) renderSequenceHint(base string) string {
	if a.pendingKey == "" || a.showHelp || a.width < 8 || a.overlays.AnyVisible() {
		return base
	}
	hints := a.sequenceHints(a.pendingKey)
	if len(hints) == 0 || len(hints)+3 > a.height-1 {
		return base
	}

	keyW := 0
	for _, h := range hints {
		keyW = max(keyW, lipgloss.Width(h.Key))
	}
	innerW := min(a.width-2, 1+keyW+2+longestDescription(hints)+1)
	descW := max(innerW-1-keyW-2-1, 0)

	keyStyle := lipgloss.NewStyle().Foreground(theme.ColorGreen).Bold(true)
	lines := make([]string, len(hints))
	for i, h := range hints {
		key := h.Key + strings.Repeat(" ", keyW-lipgloss.Width(h.Key))
		line := " " + keyStyle.Render(key) + "  " + ansi.Truncate(h.Description, descW, "…")
		lines[i] = ansi.Truncate(line, innerW, "")
	}

	popup := components.RenderPanelFull(a.pendingKey, "", strings.Join(lines, "\n"), innerW+2, len(lines), true, nil)
	x := a.width - lipgloss.Width(popup) - 1
	y := a.height - lipgloss.Height(popup) - 1
	return components.OverlayAt(base, popup, x, y, a.width, a.height)
}

func longestDescription(hints []Binding) int {
	longest := 0
	for _, h := range hints {
		longest = max(longest, lipgloss.Width(h.Description))
	}
	return longest
}
