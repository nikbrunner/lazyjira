package tui

import (
	"slices"

	"github.com/nikbrunner/lazyjira/pkg/config"
	"github.com/nikbrunner/lazyjira/pkg/tui/components"
	"github.com/nikbrunner/lazyjira/pkg/tui/views"
)

// Binding represents a single keybinding with context
type Binding struct {
	Key         string
	Description string
}

func (a *App) bind(action Action, desc string) Binding {
	return Binding{a.keymap.Keys(action), desc}
}

func (a *App) navBindings() []Binding {
	return []Binding{
		a.bind(ActNavDown, "navigate down"),
		a.bind(ActNavUp, "navigate up"),
		a.bind(ActNavTop, "go to top"),
		a.bind(ActNavBottom, "go to bottom"),
		a.bind(ActNavHalfDown, "half-page down"),
		a.bind(ActNavHalfUp, "half-page up"),
	}
}

func (a *App) detailScrollBindings() []Binding {
	return []Binding{
		a.bind(ActDetailScrollDown, "scroll detail down"),
		a.bind(ActDetailScrollUp, "scroll detail up"),
		a.bind(ActDetailHalfDown, "half-page detail down"),
		a.bind(ActDetailHalfUp, "half-page detail up"),
	}
}

// ContextBindings returns the focused pane's bindings, then the global ones.
func (a *App) ContextBindings() []Binding {
	return append(boundOnly(a.localBindings()), boundOnly(a.globalBindings())...)
}

// boundOnly drops actions that have no key in the active keymap.
func boundOnly(bindings []Binding) []Binding {
	return slices.DeleteFunc(bindings, func(b Binding) bool { return b.Key == "" })
}

func (a *App) globalBindings() []Binding {
	km := a.keymap
	return []Binding{
		{km.Keys(ActQuit), "quit"},
		{km.Keys(ActFocusProj), "focus Project selector"},
		{km.Keys(ActFocusIssueTabs), "focus Issue tabs"},
		{km.Keys(ActFocusIssues), "focus Issues"},
		{km.Keys(ActFocusInfo), "focus Issue info"},
		{km.Keys(ActFocusDetail), "focus Issue details"},
		{km.Keys(ActToggleMaximize), "maximize focused pane"},
		{"tab/shift-tab", "switch issue collection"},
		{"H/J/K/L", "move focus"},
		{km.Keys(ActSearch), "search / filter current list"},
		{km.Keys(ActRefresh), "refresh data from Jira"},
		a.bind(ActRefreshAll, "refresh all data"),
		a.bind(ActJQLSearch, "JQL search"),
		a.bind(ActIssueLookup, "open issue by key"),
		a.bind(ActToggleCommandLog, "toggle Command log"),
		{km.Keys(ActHelp), "show all keybindings"},
	}
}

func (a *App) localBindings() []Binding {
	switch {
	case a.side == sideLeft && a.leftFocus == focusIssueTabs:
		return slices.Concat([]Binding{{"enter", "focus Issues"}, {"j/k", "switch issue collection"},
			a.bind(ActJQLSearch, "JQL search from tab query"),
			a.bind(ActCopyQuery, "copy tab JQL query"),
			a.bind(ActCopyURL, "copy Jira search URL for the tab query")}, a.navBindings())

	case a.side == sideLeft && a.leftFocus == focusIssues:
		return slices.Concat([]Binding{
			a.bind(ActOpen, "open issue detail"),
			a.bind(ActFocusRight, "open issue detail"),
			a.bind(ActInfoTab, "focus Issue info"),
			a.bind(ActSelect, "mark issue"),
			a.bind(ActVisualSelect, "mark range"),
			a.bind(ActShowChildren, "show children"),
			a.bind(ActShowParent, "show parent"),
			a.bind(ActFilterPicker, "filter by status, type, priority"),
			a.bind(ActBodySearch, "filter including descriptions"),
			a.bind(ActCopyTitle, "copy key and summary, one per marked issue"),
			a.bind(ActCopyKey, "copy issue key, one per marked issue"),
			a.bind(ActCopyContent, "copy title and description as Markdown, one per marked issue"),
			a.bind(ActCopyMarkdownLink, "copy Markdown link, one per marked issue"),
			a.bind(ActCopyURL, "copy URL, one per marked issue"),
			a.bind(ActCopyRows, "copy raw row as shown, one per marked issue"),
			a.bind(ActTransition, "transition issue status, or marked issues"),
			a.bind(ActEdit, "edit issue"),
			a.bind(ActComments, "go to comments"),
			a.bind(ActPriority, "change priority"),
			a.bind(ActAssignee, "change assignee"),
			a.bind(ActBrowser, "open issue in browser, or each marked issue"),
			a.bind(ActURLPicker, "open URL picker"),
			a.bind(ActCopyBranchName, "copy branch name"),
			a.bind(ActNew, "create issue"),
			a.bind(ActCreateSubtask, "create subtask"),
			a.bind(ActFocusLeft, "clear marks, then filters"),
			a.bind(ActDuplicateIssue, "duplicate issue"),
			a.bind(ActCloseJQLTab, "close JQL tab"),
			{"[]", "switch tab"},
		}, a.customCommandBindings(config.CtxIssues), a.navBindings(), a.detailScrollBindings())

	case a.side == sideLeft && a.leftFocus == focusInfo:
		var linkBindings []Binding
		if a.infoPanel.ActiveTab() == views.InfoTabLinks {
			linkBindings = []Binding{a.bind(ActNew, "add link"), a.bind(ActDeleteLink, "remove link")}
		}
		return slices.Concat(linkBindings, []Binding{
			{"[]", "switch tab (Info/Lnk/Sub)"},
			a.bind(ActEdit, "edit field"),
			a.bind(ActTransition, "transition issue status"),
			a.bind(ActPriority, "change priority"),
			a.bind(ActAssignee, "change assignee"),
			a.bind(ActBrowser, "open issue in browser"),
			a.bind(ActURLPicker, "open URL picker"),
			a.bind(ActCopyTitle, "copy key and summary"),
			a.bind(ActCopyKey, "copy issue key"),
			a.bind(ActCopyContent, "copy title and description as Markdown"),
			a.bind(ActCopyMarkdownLink, "copy Markdown link"),
			a.bind(ActCopyURL, "copy URL"),
			a.bind(ActCopyBranchName, "copy branch name"),
			a.bind(ActCreateSubtask, "create subtask (Sub tab)"),
			a.bind(ActFocusRight, "next panel"),
			a.bind(ActFocusLeft, "previous panel"),
		}, a.customCommandBindings(config.CtxInfo), a.navBindings(), a.detailScrollBindings())

	case a.side == sideLeft && a.leftFocus == focusProjects:
		return slices.Concat([]Binding{
			a.bind(ActOpen, "choose project"),
			a.bind(ActCopyKey, "copy project key"),
			a.bind(ActCopyURL, "copy project URL"),
		}, a.customCommandBindings(config.CtxProjects), a.navBindings())

	case a.side == sideRight:
		bindings := []Binding{
			{"[]", "previous/next tab"},
			a.bind(ActFocusLeft, "back to left panel"),
			a.bind(ActInfoTab, "focus info panel"),
			a.bind(ActPriority, "change priority"),
			a.bind(ActAssignee, "change assignee"),
			a.bind(ActBrowser, "open in browser"),
			a.bind(ActURLPicker, "open URL picker"),
			a.bind(ActCopyTitle, "copy key and summary"),
			a.bind(ActCopyKey, "copy issue key"),
			a.bind(ActCopyContent, "copy title and description as Markdown"),
			a.bind(ActCopyMarkdownLink, "copy Markdown link"),
			a.bind(ActCopyURL, "copy URL"),
			a.bind(ActCopyBranchName, "copy branch name"),
		}
		if a.detailView.ActiveTab() == views.TabComments {
			bindings = append(bindings,
				a.bind(ActEdit, "edit comment"),
				a.bind(ActNew, "new comment"),
			)
		} else {
			bindings = append(bindings,
				a.bind(ActEdit, "edit issue"),
			)
		}
		bindings = append(bindings, a.customCommandBindings(config.CtxDetail)...)
		if a.detailView.ActiveTab() == views.TabComments {
			bindings = append(bindings, a.customCommandBindings(config.CtxDetailComments)...)
		}
		return append(bindings, a.navBindings()...)
	}

	return nil
}

func (a *App) helpBarItems() []components.HelpItem {
	// Overlay-specific hints take priority over panel hints
	switch {
	case a.createForm.IsVisible():
		save := "create"
		if a.createCtx.editKey != "" {
			save = "save"
		}
		items := []components.HelpItem{
			{Key: "tab", Description: "next panel"},
			{Key: "ctrl+s", Description: save},
			{Key: "esc", Description: "cancel"},
		}
		switch a.createForm.FocusedPanel() { //nolint:exhaustive
		case components.CreatePanelFields:
			items = append(items,
				components.HelpItem{Key: "e", Description: "edit"},
				components.HelpItem{Key: "/", Description: "filter"},
			)
		case components.CreatePanelDescription:
			items = append(items,
				components.HelpItem{Key: "ctrl+g", Description: "edit in $EDITOR"},
				components.HelpItem{Key: "ctrl+v", Description: "paste image"},
				components.HelpItem{Key: "shift+enter", Description: "new line"},
			)
		}
		return items
	case a.jqlModal.IsVisible():
		return []components.HelpItem{
			{Key: "enter", Description: "search"},
			{Key: "tab", Description: "switch focus"},
			{Key: "esc", Description: "cancel"},
		}
	case a.showHelp:
		return []components.HelpItem{
			{Key: "/", Description: "filter"},
			{Key: "esc", Description: "close"},
		}
	case a.confirmModal.IsVisible():
		return []components.HelpItem{
			{Key: "y", Description: "yes"},
			{Key: "n", Description: "no"},
		}
	case a.diffView.IsVisible():
		return []components.HelpItem{
			{Key: "enter", Description: "confirm"},
			{Key: "esc", Description: "cancel"},
		}
	case a.inputModal.IsVisible():
		return []components.HelpItem{
			{Key: "enter", Description: "confirm"},
			{Key: "esc", Description: "cancel"},
		}
	case a.modal.IsVisible() && a.modal.IsChecklist():
		return []components.HelpItem{
			{Key: "space", Description: "toggle"},
			{Key: "/", Description: "search"},
			{Key: "enter", Description: "confirm"},
			{Key: "esc", Description: "cancel"},
		}
	case a.modal.IsVisible():
		return []components.HelpItem{
			{Key: "/", Description: "search"},
			{Key: "enter", Description: "select"},
			{Key: "esc", Description: "cancel"},
		}
	}

	km := a.keymap
	return append(a.issueListStateHints(),
		components.HelpItem{Key: km.Keys(ActSearch), Description: "search"},
		components.HelpItem{Key: km.Keys(ActJQLSearch), Description: "JQL search"},
		components.HelpItem{Key: km.Keys(ActIssueLookup), Description: "open by key"},
		components.HelpItem{Key: km.Keys(ActRefresh), Description: "refresh"},
		components.HelpItem{Key: km.Keys(ActQuit), Description: "quit"},
		components.HelpItem{Key: km.Keys(ActHelp), Description: "keybindings", Pinned: true},
	)
}

// issueListStateHints names what the next esc clears in the Issues panel,
// in clearIssueListLayer order.
func (a *App) issueListStateHints() []components.HelpItem {
	key := a.keymap.Keys(ActFocusLeft)
	if key == "" || a.side != sideLeft || a.leftFocus != focusIssues {
		return nil
	}
	switch {
	case a.issuesList.HasMarks():
		return []components.HelpItem{{Key: key, Description: "clear marks"}}
	case a.issuesList.IsFiltered(), a.issuesList.IsPickerFiltered():
		return []components.HelpItem{{Key: key, Description: "clear filter"}}
	}
	return nil
}
