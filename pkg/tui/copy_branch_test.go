package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nikbrunner/lazyjira/pkg/config"
	"github.com/nikbrunner/lazyjira/pkg/jira"
)

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestCopyBranchName_UsesBranchFormat(t *testing.T) {
	original := runExternalCommand
	t.Cleanup(func() { runExternalCommand = original })
	var copied string
	runExternalCommand = func(input string, _ bool, _ string, _ ...string) { copied = input }

	tests := []struct {
		name    string
		rules   []config.BranchFormatRule
		summary string
		want    string
	}{
		{name: "default", want: "websdk-218-web-ui-audit-skills"},
		{name: "UTF-8 truncation boundary", summary: strings.Repeat("a", 48) + "é", want: "websdk-218-" + strings.Repeat("a", 48)},
		{name: "type rule", rules: []config.BranchFormatRule{
			{When: config.BranchFormatCondition{Type: "Bug"}, Template: "fix/{{.Key}}"},
			{When: config.BranchFormatCondition{Type: "Story"}, Template: "story/{{.Key}}-{{.Summary}}"},
			{When: config.BranchFormatCondition{Type: "*"}, Template: "fallback/{{.Key}}"},
		}, want: "story/websdk-218-web-ui-audit-skills"},
		{name: "catch all", rules: []config.BranchFormatRule{
			{When: config.BranchFormatCondition{Type: "*"}, Template: "{{.ParentKey}}/{{.ProjectKey}}-{{.Number}}"},
		}, want: "websdk-100/websdk-218"},
		{name: "unmatched rule", rules: []config.BranchFormatRule{
			{When: config.BranchFormatCondition{Type: "Bug"}, Template: "fix/{{.Key}}"},
		}, want: "websdk-218-web-ui-audit-skills"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := focusApp(t)
			app.side = sideLeft
			app.leftFocus = focusIssues
			app.cfg.Git.BranchFormat = tt.rules
			app.issuesList.SetIssues([]jira.Issue{{Key: "OTHER-1", Summary: "List selection"}})
			app.previewKey = "WEBSDK-218"
			app.issueCache[app.previewKey] = &jira.Issue{
				Key: app.previewKey, Summary: "Web UI audit skills", IssueType: &jira.IssueType{Name: "Story"},
				Parent: &jira.Issue{Key: "WEBSDK-100"},
			}
			if tt.summary != "" {
				app.issueCache[app.previewKey].Summary = tt.summary
			}
			copied = ""

			_, _ = app.handleKeyMsg(runeKey('b'))
			if copied != tt.want {
				t.Errorf("clipboard = %q, want %q", copied, tt.want)
			}
		})
	}
}

//nolint:paralleltest // Replaces the process-wide clipboard command runner.
func TestCopyBranchName_ConfiguredKeyAndContext(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LAZYJIRA_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(`keybinding:
  issues:
    copyBranchName: "w"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	original := runExternalCommand
	t.Cleanup(func() { runExternalCommand = original })
	var copied string
	runExternalCommand = func(input string, _ bool, _ string, _ ...string) { copied = input }

	for _, context := range []string{"issues", "info", "detail", "projects", "no issue"} {
		t.Run(context, func(t *testing.T) {
			app := focusApp(t)
			cfgCopy := *cfg
			app.cfg = &cfgCopy
			app.keymap = KeymapFromConfig(cfg.Keybinding)
			app.side = sideLeft
			app.leftFocus = focusIssues
			app.issuesList.SetIssues([]jira.Issue{{Key: "WEBSDK-218", Summary: "List title"}})
			app.previewKey = "WEBSDK-9"
			app.issueCache[app.previewKey] = &jira.Issue{Key: app.previewKey, Summary: "Preview title"}
			want := "websdk-9-preview-title"
			switch context {
			case "info":
				app.leftFocus = focusInfo
			case "detail":
				app.side = sideRight
			case "projects":
				app.leftFocus = focusProjects
				want = ""
			case "no issue":
				app.previewKey = ""
				app.issuesList.SetIssues(nil)
				want = ""
			}
			copied = ""

			_, _ = app.handleKeyMsg(runeKey('w'))

			if copied != want {
				t.Errorf("clipboard = %q, want %q", copied, want)
			}
		})
	}
}
