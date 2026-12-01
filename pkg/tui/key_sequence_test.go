package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nikbrunner/lazyjira/pkg/config"
	"github.com/nikbrunner/lazyjira/pkg/internal/testkit"
	"github.com/nikbrunner/lazyjira/pkg/jira"
	"github.com/nikbrunner/lazyjira/pkg/jira/jiratest"
	"github.com/nikbrunner/lazyjira/pkg/tui/components"
	"github.com/nikbrunner/lazyjira/pkg/tui/keyname/keytest"
)

func sequenceApp(t *testing.T) *App {
	t.Helper()
	app := newAppWithFake(t, &jiratest.FakeClient{T: t})
	app.keymap = DefaultKeymap()
	app.issuesList.ResolveNav = func(key string) components.NavAction { return app.keymap.MatchNav(key) }
	app.issuesList.SetFocused(true)
	app.issuesList.SetIssues([]jira.Issue{
		{Key: "PLAT-1", Summary: "One"}, {Key: "PLAT-2", Summary: "Two"}, {Key: "PLAT-3", Summary: "Three"}, {Key: "PLAT-4", Summary: "Four"},
	})
	app.side = sideLeft
	app.leftFocus = focusIssues
	app.issuesList.Cursor = 2
	return app
}

func TestKeySequence_GGJumpsToTop(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)

	app.Update(runeKey('g'))
	if app.issuesList.Cursor != 2 {
		t.Fatalf("cursor after g = %d, want it to wait for the second key", app.issuesList.Cursor)
	}
	app.Update(runeKey('g'))
	if app.issuesList.Cursor != 0 {
		t.Errorf("cursor after gg = %d, want 0", app.issuesList.Cursor)
	}
}

func TestKeySequence_OtherKeyCancelsAndIsSwallowed(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)

	app.Update(runeKey('g'))
	app.Update(runeKey('j'))
	if app.issuesList.Cursor != 2 {
		t.Errorf("cursor after g j = %d, want j swallowed", app.issuesList.Cursor)
	}
	testkit.AssertEqual(t, "pending key", app.pendingKey, "")
	app.Update(runeKey('j'))
	if app.issuesList.Cursor != 3 {
		t.Errorf("cursor after g j j = %d, want the sequence cancelled", app.issuesList.Cursor)
	}
}

func TestKeySequence_ConfiguredSingleKeyActsImmediately(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.keymap = KeymapFromConfig(config.KeybindingConfig{Navigation: config.NavigationKeys{Top: "g"}})

	app.Update(runeKey('g'))
	if app.issuesList.Cursor != 0 {
		t.Errorf("cursor after configured g = %d, want 0", app.issuesList.Cursor)
	}
}

func TestKeySequence_CustomCommandKeyIsNotHeld(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.customCmds = []config.ResolvedCustomCommand{resolvedCommand(t, "g", "go", "true", config.CtxIssues)}

	if _, buffered := app.resolveKeySequence(runeKey('g')); buffered {
		t.Error("g bound to a custom command should not wait for a sequence")
	}
}

func sequenceKey(seq string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyExtended, Text: seq}
}

func pressSequence(app *App, keys string) {
	for _, r := range keys {
		app.Update(runeKey(r))
	}
}

func TestKeySequence_CopyKeysUseYPrefix(t *testing.T) {
	t.Parallel()
	km := DefaultKeymap()
	for key, want := range map[string]Action{
		"yt": ActCopyTitle, "yk": ActCopyKey, "yq": ActCopyQuery, "yi": ActCopyContent,
		"yu": ActCopyURL, "ym": ActCopyMarkdownLink, "yr": ActCopyRows, "yb": ActCopyBranchName,
	} {
		testkit.AssertEqual(t, key, km.Match(key), want)
	}
	for _, key := range []string{"y", "yy", "yd", "Y", "ctrl+y", "alt+y", "b", "B", "w", "W"} {
		testkit.AssertEqual(t, key+" unbound", km.Match(key), Action(""))
	}
	testkit.AssertEqual(t, "y starts a sequence", km.IsSequencePrefix("y"), true)
}

func TestKeySequence_PendingYWaitsForSecondKey(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)

	app.Update(runeKey('y'))

	testkit.AssertEqual(t, "pending key", app.pendingKey, "y")
	app.Update(runeKey('x'))
	testkit.AssertEqual(t, "pending key after x", app.pendingKey, "")
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_PendingKeyDroppedWhenOverlayTakesKey(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	app.overlays = components.OverlayStack{&app.modal}
	app.Update(runeKey('y'))
	app.modal.ShowError("Error", []components.ModalItem{{Label: "boom"}})

	if strings.Contains(ansi.Strip(app.render()), "copy URL") {
		t.Error("hint popup drawn while an overlay is visible")
	}
	app.Update(runeKey('j'))
	testkit.AssertEqual(t, "pending key", app.pendingKey, "")

	app.modal.Hide()
	app.Update(runeKey('u'))

	testkit.AssertEqual(t, "copied", len(calls.copied), 0)
}

func TestKeySequence_EscAbandonsSequenceWithoutClearingMarks(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.Update(runeKey('v'))
	app.issuesList.Cursor = 3
	app.Update(runeKey('y'))

	app.Update(keytest.Press(escKey))

	testkit.AssertEqual(t, "pending key", app.pendingKey, "")
	testkit.AssertEqual(t, "marks kept", app.issuesList.HasMarks(), true)
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_ConfiguredSingleKeyCopiesImmediately(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)
	app.keymap = KeymapFromConfig(config.KeybindingConfig{Issues: config.IssueKeys{CopyTitle: "y"}})

	app.Update(runeKey('y'))

	testkit.AssertEqual(t, "pending key", app.pendingKey, "")
	testkit.AssertEqual(t, "copied", calls.lastCopied(t), "PLAT-3 Three")
}

func TestKeySequence_CustomCommandYIsNotHeld(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.customCmds = []config.ResolvedCustomCommand{resolvedCommand(t, "y", "yank", "true", config.CtxIssues)}

	if _, buffered := app.resolveKeySequence(runeKey('y')); buffered {
		t.Error("y bound to a custom command should not wait for a sequence")
	}
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_PreviousCopyKeysDoNothing(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)

	for _, key := range []tea.KeyPressMsg{runeKey('Y'), runeKey('b'), keytest.Press("ctrl+y"), keytest.Press("alt+y")} {
		app.Update(key)
	}

	testkit.AssertEqual(t, "copied", len(calls.copied), 0)
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_CopyWorksAcrossPanels(t *testing.T) {
	tests := []struct {
		name  string
		setup func(app *App)
		keys  string
		want  string
	}{
		{"issues title", func(app *App) {}, "yt", "PLAT-3 Three"},
		{"issues key", func(app *App) {}, "yk", "PLAT-3"},
		{"issues URL", func(app *App) {}, "yu", "https://jira.example/browse/PLAT-3"},
		{"info title", func(app *App) { app.leftFocus = focusInfo }, "yt", "PLAT-3 Three"},
		{"info key", func(app *App) { app.leftFocus = focusInfo }, "yk", "PLAT-3"},
		{"info Markdown link", func(app *App) { app.leftFocus = focusInfo }, "ym", "[PLAT-3 Three](https://jira.example/browse/PLAT-3)"},
		{"detail title", func(app *App) { app.side = sideRight }, "yt", "PLAT-3 Three"},
		{"detail key", func(app *App) { app.side = sideRight }, "yk", "PLAT-3"},
		{"detail branch name", func(app *App) { app.side = sideRight }, "yb", "plat-3-three"},
		{"tabs query", func(app *App) { tabsFocused(app, "project = PLAT") }, "yq", "project = PLAT"},
		{"tabs search URL", func(app *App) { tabsFocused(app, "project = PLAT AND a=b") }, "yu",
			"https://jira.example/issues/?jql=project+%3D+PLAT+AND+a%3Db"},
		{"projects key", func(app *App) { app.leftFocus = focusProjects; app.projectKey = testProject }, "yk", testProject},
		{"projects URL", func(app *App) { app.leftFocus = focusProjects; app.projectKey = testProject }, "yu", "https://jira.example/browse/PLAT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubExternal(t)
			app := sequenceApp(t)
			app.cfg.Jira.Host = "https://jira.example"
			tt.setup(app)

			pressSequence(app, tt.keys)

			testkit.AssertEqual(t, "copied", calls.lastCopied(t), tt.want)
		})
	}
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_CopyKeysInVisualMode(t *testing.T) {
	tests := []struct {
		keys string
		want string
	}{
		{"yt", "PLAT-2 Two\nPLAT-3 Three"},
		{"yk", "PLAT-2\nPLAT-3"},
		{"yr", "PLAT-2 Two\nPLAT-3 Three"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			calls := stubExternal(t)
			app := sequenceApp(t)
			app.issuesList.SetFields([]string{"key", "summary"})
			app.issuesList.Cursor = 1
			app.Update(runeKey('v'))
			app.issuesList.Cursor = 2

			pressSequence(app, tt.keys)

			testkit.AssertEqual(t, "copied", calls.lastCopied(t), tt.want)
			testkit.AssertEqual(t, "marks cleared", app.issuesList.HasMarks(), false)
		})
	}
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_CopyContent(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)
	app.converter = BuiltinConverter{}
	app.cfg.Sanitize = config.SanitizeConfig{Remove: []string{"[", "]"}}
	app.issuesList.SetIssues([]jira.Issue{
		{Key: "PLAT-1", Summary: "[web] One", Description: "First"},
		{Key: "PLAT-2", Summary: "Two"},
		{Key: "PLAT-3", Summary: "Three", DescriptionADF: map[string]any{
			"type": "doc", "version": 1,
			"content": []any{map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Body"}}}},
		}},
	})

	pressSequence(app, "yd")
	testkit.AssertEqual(t, "yd is unbound", len(calls.copied), 0)

	app.issuesList.Cursor = 0
	pressSequence(app, "yi")
	testkit.AssertEqual(t, "plain description", calls.lastCopied(t), "# PLAT-1 web One\n\nFirst")
	if !strings.Contains(app.helpBar.View(), "Copied 1 issue") {
		t.Errorf("status missing from %q", app.helpBar.View())
	}

	app.issuesList.Cursor = 2
	pressSequence(app, "yi")
	testkit.AssertEqual(t, "ADF description", calls.lastCopied(t), "# PLAT-3 Three\n\nBody")

	app.issuesList.Cursor = 1
	pressSequence(app, "yi")
	testkit.AssertEqual(t, "empty description copies the heading", calls.lastCopied(t), "# PLAT-2 Two")

	app.issuesList.Cursor = 0
	app.Update(runeKey('v'))
	app.issuesList.Cursor = 2
	pressSequence(app, "yi")
	testkit.AssertEqual(t, "marked blocks", calls.lastCopied(t),
		"# PLAT-1 web One\n\nFirst\n\n# PLAT-2 Two\n\n# PLAT-3 Three\n\nBody")
	testkit.AssertEqual(t, "marks cleared", app.issuesList.HasMarks(), false)
}

func tabsFocused(app *App, jql string) {
	app.side = sideLeft
	app.leftFocus = focusIssueTabs
	app.issuesList.AddJQLTab(jql)
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_ConfiguredTabQueryResolvesTemplate(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)
	app.projectKey = testProject
	app.issuesList.SetTabs([]config.IssueTabConfig{{Name: "All", JQL: "project = {{.ProjectKey}}"}})
	app.leftFocus = focusIssueTabs

	pressSequence(app, "yq")

	testkit.AssertEqual(t, "copied", calls.lastCopied(t), `project = "PLAT"`)
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_TabWithoutQueryAndProjectWithoutKeyCopyNothing(t *testing.T) {
	calls := stubExternal(t)
	app := sequenceApp(t)
	app.issuesList.SetTabs([]config.IssueTabConfig{{Name: "Empty"}})
	app.leftFocus = focusIssueTabs

	pressSequence(app, "yq")
	testkit.AssertEqual(t, "copied from tab", len(calls.copied), 0)
	if !strings.Contains(app.helpBar.View(), "no JQL query") {
		t.Errorf("status missing from %q", app.helpBar.View())
	}

	app.leftFocus = focusProjects
	app.projectKey = ""
	pressSequence(app, "yk")
	testkit.AssertEqual(t, "copied from projects", len(calls.copied), 0)
	if !strings.Contains(app.helpBar.View(), "No project selected") {
		t.Errorf("status missing from %q", app.helpBar.View())
	}
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestKeySequence_UnlistedCompletionsDoNothing(t *testing.T) {
	tests := []struct {
		name  string
		focus focusPanel
		keys  []string
	}{
		{"projects", focusProjects, []string{"yt", "yq", "yi", "ym", "yb", "yr"}},
		{"issue tabs", focusIssueTabs, []string{"yk", "yt", "yi", "ym", "yb", "yr"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubExternal(t)
			app := sequenceApp(t)
			app.leftFocus = tt.focus

			for _, keys := range tt.keys {
				pressSequence(app, keys)
				testkit.AssertEqual(t, keys+" pending", app.pendingKey, "")
			}

			testkit.AssertEqual(t, "copied", len(calls.copied), 0)
		})
	}
}

func TestKeySequence_ConfiguredSequenceOutsideContextListsStillFires(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.keymap = KeymapFromConfig(config.KeybindingConfig{Universal: config.UniversalKeys{NextTab: "gt"}})
	app.issuesList.SetTabs([]config.IssueTabConfig{{Name: "A", JQL: "a"}, {Name: "B", JQL: "b"}})

	pressSequence(app, "gt")

	testkit.AssertEqual(t, "tab index", app.issuesList.GetTabIndex(), 1)
}

func TestKeySequence_HelpScreenHoldsOnlyNavigationPrefixes(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.showHelp = true

	app.Update(runeKey('y'))
	testkit.AssertEqual(t, "y not held", app.pendingKey, "")
	app.Update(keytest.Press(escKey))
	testkit.AssertEqual(t, "esc closes help", app.showHelp, false)

	app.showHelp = true
	app.Update(runeKey('g'))
	testkit.AssertEqual(t, "g held for gg", app.pendingKey, "g")
}

func TestKeySequence_PrefixNotHeldWithoutCompletionsInPane(t *testing.T) {
	t.Parallel()
	app := sequenceApp(t)
	app.issuesList.SetTabs([]config.IssueTabConfig{{Name: "A", JQL: "a"}, {Name: "B", JQL: "b"}})
	app.leftFocus = focusIssueTabs

	app.Update(runeKey('y'))
	testkit.AssertEqual(t, "y completes yq and yu in the Issue tabs pane", app.pendingKey, "y")
	app.Update(keytest.Press(escKey))

	app.keymap = KeymapFromConfig(config.KeybindingConfig{Issues: config.IssueKeys{CopyQuery: "Q", CopyURL: "U"}})
	app.Update(runeKey('y'))
	testkit.AssertEqual(t, "pending key", app.pendingKey, "")
	app.Update(runeKey('j'))

	testkit.AssertEqual(t, "tab index", app.issuesList.GetTabIndex(), 1)
}
