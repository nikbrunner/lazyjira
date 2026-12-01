package tui

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nikbrunner/lazyjira/pkg/config"
	"github.com/nikbrunner/lazyjira/pkg/internal/testkit"
	"github.com/nikbrunner/lazyjira/pkg/tui/keyname/keytest"
)

func hintLines(hints []Binding) []string {
	lines := make([]string, len(hints))
	for i, h := range hints {
		lines[i] = h.Key + " " + h.Description
	}
	return lines
}

func TestSequenceHints_YListsCopyActionsInIssues(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)

	testkit.AssertSliceEqual(t, "hints", hintLines(app.sequenceHints("y")), []string{
		"t copy key and summary",
		"k copy issue key",
		"i copy title and description as Markdown",
		"m copy Markdown link",
		"u copy URL",
		"r copy raw row as shown",
		"b copy branch name",
	})
}

func TestSequenceHints_InfoAndDetailOmitRows(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(*App){
		"info":   func(app *App) { app.leftFocus = focusInfo },
		"detail": func(app *App) { app.side = sideRight },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			app := sequenceApp(t)
			setup(app)

			testkit.AssertSliceEqual(t, "hints", hintLines(app.sequenceHints("y")), []string{
				"t copy key and summary",
				"k copy issue key",
				"i copy title and description as Markdown",
				"m copy Markdown link",
				"u copy URL",
				"b copy branch name",
			})
		})
	}
}

func TestSequenceHints_GListsTop(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)

	testkit.AssertSliceEqual(t, "hints", hintLines(app.sequenceHints("g")), []string{"g go to top"})
}

func TestSequenceHints_TabsAndProjectsPanes(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)

	app.leftFocus = focusIssueTabs
	testkit.AssertSliceEqual(t, "tabs", hintLines(app.sequenceHints("y")), []string{
		"q copy tab JQL query",
		"u copy Jira search URL for the tab query",
	})

	app.leftFocus = focusProjects
	testkit.AssertSliceEqual(t, "projects", hintLines(app.sequenceHints("y")), []string{
		"k copy project key",
		"u copy project URL",
	})
}

func TestSequenceHints_FollowUserOverrides(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.keymap = KeymapFromConfig(config.KeybindingConfig{Issues: config.IssueKeys{CopyURL: "yx", CopyRows: "R"}})

	lines := hintLines(app.sequenceHints("y"))
	if !strings.Contains(strings.Join(lines, "|"), "x copy URL") {
		t.Errorf("override missing from %v", lines)
	}
	for _, line := range lines {
		if strings.Contains(line, "row") || strings.HasPrefix(line, "u ") {
			t.Errorf("moved action still listed: %q", line)
		}
	}
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestSequenceHint_ShownWhilePendingAndGoneAfterwards(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	app.Update(runeKey('y'))
	view := ansi.Strip(app.render())
	for _, want := range []string{"copy URL", "copy title and description", "copy branch name"} {
		if !strings.Contains(view, want) {
			t.Errorf("hint popup misses %q", want)
		}
	}
	lines := strings.Split(view, "\n")
	if !strings.Contains(lines[len(lines)-2], "╯") {
		t.Errorf("popup should end right above the bottom bar, got %q", lines[len(lines)-2])
	}

	app.Update(runeKey('u'))
	if strings.Contains(ansi.Strip(app.render()), "copy URL") {
		t.Error("popup remains after the sequence completed")
	}
	testkit.AssertEqual(t, "copied", len(calls.copied) > 0, true)

	app.Update(runeKey('y'))
	app.Update(keytest.Press(escKey))
	if strings.Contains(ansi.Strip(app.render()), "copy URL") {
		t.Error("popup remains after esc")
	}
	testkit.AssertEqual(t, "marks and focus untouched by esc", app.leftFocus, focusIssues)

	app.Update(runeKey('y'))
	app.Update(runeKey('j'))
	if strings.Contains(ansi.Strip(app.render()), "copy URL") {
		t.Error("popup remains after an unrelated key")
	}
}

func TestSequenceHint_HiddenWhenItDoesNotFit(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.pendingKey = "y"
	app.width = 120

	for height, wantShown := range map[int]bool{10: false, 11: true} {
		app.height = height
		base := testkit.BlankCanvas(app.width, app.height)
		testkit.AssertEqual(t, "popup shown at height "+strconv.Itoa(height), app.renderSequenceHint(base) != base, wantShown)
	}
}

func TestSequenceHint_LongKeyStaysInsideTerminal(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.keymap = KeymapFromConfig(config.KeybindingConfig{Issues: config.IssueKeys{CopyURL: "y" + strings.Repeat("x", 80)}})
	app.pendingKey = "y"
	app.width = 40
	app.height = 30

	out := app.renderSequenceHint(testkit.BlankCanvas(app.width, app.height))

	for _, line := range strings.Split(out, "\n") {
		if w := ansi.StringWidth(line); w > app.width {
			t.Fatalf("line width %d exceeds terminal width %d: %q", w, app.width, ansi.Strip(line))
		}
	}
	if !strings.Contains(ansi.Strip(out), "╭") {
		t.Error("popup missing")
	}
}

func TestCopyToast_HiddenWhileSequencePending(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.width = 120
	app.height = 30
	app.toastText = "Copied"
	base := testkit.BlankCanvas(app.width, app.height)

	testkit.AssertEqual(t, "toast drawn without pending key", app.renderCopyToast(base) != base, true)
	app.pendingKey = "y"
	testkit.AssertEqual(t, "toast hidden with pending key", app.renderCopyToast(base), base)
}

func TestSequenceHint_HiddenWithoutCompletions(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.keymap = KeymapFromConfig(config.KeybindingConfig{Issues: config.IssueKeys{CopyKey: "K", CopyURL: "U"}})
	app.leftFocus = focusProjects
	app.pendingKey = "y"
	app.width = 120
	app.height = 30
	base := testkit.BlankCanvas(app.width, app.height)

	testkit.AssertEqual(t, "no completions", len(app.sequenceHints("y")), 0)
	testkit.AssertEqual(t, "popup hidden", app.renderSequenceHint(base), base)
}
