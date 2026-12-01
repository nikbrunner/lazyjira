package tui

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nikbrunner/lazyjira/pkg/ascii"
	"github.com/nikbrunner/lazyjira/pkg/git"
	"github.com/nikbrunner/lazyjira/pkg/jira"
	"github.com/nikbrunner/lazyjira/pkg/tui/components"
	"github.com/nikbrunner/lazyjira/pkg/tui/keyname"
	"github.com/nikbrunner/lazyjira/pkg/tui/navstack"
	"github.com/nikbrunner/lazyjira/pkg/tui/views"
)

// handleKeyMsg dispatches keyboard actions.
// Returns (nil, nil) if the key was not handled and should be forwarded to the focused panel
func (a *App) handleKeyMsg(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	a.helpBar.SetStatusMsg("")

	if a.showHelp {
		return a.handleHelpKeys(msg)
	}
	// Custom commands take precedence over built-in keybindings so users
	// can override any action they want, except the marking keys while
	// issues are marked.
	if !a.isMarkingKey(keyname.Of(msg)) {
		if m, cmd, ok := a.handleCustomCommand(keyname.Of(msg)); ok {
			return m, cmd
		}
	}
	if m, cmd, ok := a.handleSpatialFocus(keyname.Of(msg)); ok {
		return m, cmd
	}
	if keyname.Of(msg) == "tab" {
		return a, a.switchIssueCollection(1)
	}
	if keyname.Of(msg) == "shift+tab" {
		return a, a.switchIssueCollection(-1)
	}

	action := a.keymap.Match(keyname.Of(msg))
	if a.side == sideLeft && a.leftFocus == focusIssueTabs {
		switch keyname.Of(msg) {
		case "j":
			return a, a.switchIssueCollection(1)
		case "k":
			return a, a.switchIssueCollection(-1)
		}
	}

	if action == ActFocusLeft && a.side == sideLeft && a.leftFocus == focusIssues && a.clearIssueListLayer() {
		return a, nil
	}

	// ActFocusLeft closes an issue opened by key and, in the hierarchy tab,
	// pops a NavFrame instead of shifting focus.
	if action == ActFocusLeft {
		if cmd, ok := a.goBack(); ok {
			return a, cmd
		}
	}

	if action == ActFocusLeft && a.maximized {
		if a.side == sideRight {
			a.maximizedPane = focusIssues
			a.side = sideLeft
			a.leftFocus = focusIssues
			a.updateFocusHints()
			a.updateFocusState()
			return a, nil
		}
		if a.leftFocus == focusIssues {
			a.toggleMaximize(focusIssues)
			return a, nil
		}
	}

	switch action { //nolint:exhaustive
	case ActQuit:
		return a, tea.Quit
	case ActHelp:
		a.showHelp = true
		a.helpCursor = 0
		a.helpOffset = 0
		a.helpFilter = ""
		a.helpSearching = false
		return a, nil
	case ActToggleCommandLog:
		a.logHidden = !a.logHidden
		a.layoutPanels()
		return a, nil
	case ActSearch:
		return a.handleActionSearch(false)
	case ActBodySearch:
		return a.handleActionSearch(true)
	case ActSelect:
		return a.handleActionSelect()
	case ActOpen:
		if a.side == sideLeft && a.leftFocus == focusProjects {
			a.openProjectPicker()
			return a, nil
		}
		if a.side == sideLeft && a.leftFocus == focusIssueTabs {
			a.focusPane(focusIssues)
			return a, nil
		}
		return a.handleActionOpen()
	case ActVisualSelect:
		if a.side == sideLeft && a.leftFocus == focusIssues {
			a.issuesList.ToggleVisual()
		}
		return a, nil
	case ActFilterPicker:
		if a.side == sideLeft && a.leftFocus == focusIssues {
			a.openFilterPicker()
		}
		return a, nil
	case ActURLPicker:
		return a.handleActionURLPicker()
	case ActEdit:
		return a.handleActionEdit()
	case ActCopyBranchName:
		return a.handleActionCopyBranchName()
	case ActShowParent:
		if cmd, ok := a.showParent(); ok {
			return a, cmd
		}
		return a, nil
	case ActShowChildren:
		if cmd, ok := a.showChildren(); ok {
			return a, cmd
		}
		return a, nil
	case ActToggleMaximize:
		if a.side == sideRight {
			a.toggleMaximize(focusDetailPane)
		} else if a.leftFocus == focusIssues {
			a.toggleMaximize(focusIssues)
		}
		return a, nil
	}

	if m, cmd, ok := a.handleFocusAction(action); ok {
		return m, cmd
	}
	if m, cmd, ok := a.handleTabAction(action); ok {
		return m, cmd
	}
	if m, cmd, ok := a.handleIssueAction(action); ok {
		return m, cmd
	}

	if a.side == sideLeft && (a.leftFocus == focusIssues || a.leftFocus == focusInfo) {
		if m, cmd, ok := a.handleDetailScroll(msg); ok {
			return m, cmd
		}
	}

	return nil, nil
}

func (a *App) handleDetailScroll(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	key := keyname.Of(msg)
	switch {
	case key == a.keymap.Keys(ActDetailScrollDown):
		if !a.maximized || a.maximizedPane != focusIssues {
			a.detailView.ScrollBy(1)
		}
		return a, nil, true
	case key == a.keymap.Keys(ActDetailScrollUp):
		if !a.maximized || a.maximizedPane != focusIssues {
			a.detailView.ScrollBy(-1)
		}
		return a, nil, true
	case key == a.keymap.Keys(ActDetailHalfDown):
		a.detailView.ScrollBy(a.detailView.VisibleRows() / 2)
		return a, nil, true
	case key == a.keymap.Keys(ActDetailHalfUp):
		a.detailView.ScrollBy(-a.detailView.VisibleRows() / 2)
		return a, nil, true
	case key == "ctrl+d" || key == "ctrl+u":
		return a, nil, true
	}
	return nil, nil, false
}

func (a *App) handleHelpKeys(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if a.helpSearching {
		return a.handleHelpSearchKey(msg)
	}

	bindings := a.filteredHelpBindings()
	key := keyname.Of(msg)

	if key == "/" {
		a.helpSearching = true
		a.helpSearch.SetValue("")
		a.helpSearch.SetWidth(a.width - 5)
		return a, nil
	}
	if key == "esc" || key == "q" || key == "?" {
		a.showHelp = false
		a.helpFilter = ""
		a.helpSearching = false
		return a, nil
	}

	switch a.keymap.MatchNav(key) {
	case components.NavNone:
	case components.NavDown:
		if a.helpCursor < len(bindings)-1 {
			a.helpCursor++
		}
	case components.NavUp:
		if a.helpCursor > 0 {
			a.helpCursor--
		}
	case components.NavTop:
		a.helpCursor = 0
	case components.NavBottom:
		if len(bindings) > 0 {
			a.helpCursor = len(bindings) - 1
		}
	case components.NavHalfDown:
		halfPage := max(1, min(len(bindings), a.height-8)/2)
		a.helpCursor += halfPage
		if a.helpCursor >= len(bindings) {
			a.helpCursor = len(bindings) - 1
		}
	case components.NavHalfUp:
		halfPage := max(1, min(len(bindings), a.height-8)/2)
		a.helpCursor -= halfPage
		if a.helpCursor < 0 {
			a.helpCursor = 0
		}
	}
	return a, nil
}

func (a *App) handleHelpSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	filtered := a.filteredHelpBindings()
	switch keyname.Of(msg) {
	case "enter":
		a.helpConfirmSearch()
	case "esc":
		a.helpSearching = false
		a.helpFilter = ""
		a.helpCursor = 0
	case "down", components.KeyCtrlJ:
		if a.helpCursor < len(filtered)-1 {
			a.helpCursor++
		}
	case "up", components.KeyCtrlK:
		if a.helpCursor > 0 {
			a.helpCursor--
		}
	default:
		a.updateHelpSearch(msg)
	}
	return a, nil
}

func (a *App) updateHelpSearch(msg tea.Msg) {
	updated, changed := a.helpSearch.Update(msg)
	a.helpSearch = updated
	if changed {
		a.helpFilter = a.helpSearch.Value()
		a.helpCursor = 0
	}
}

func (a *App) helpConfirmSearch() {
	var matchedBinding *Binding
	filtered := a.filteredHelpBindings()
	if a.helpCursor >= 0 && a.helpCursor < len(filtered) {
		b := filtered[a.helpCursor]
		matchedBinding = &b
	}
	a.helpSearching = false
	a.helpFilter = ""
	a.helpSearch.SetValue("")
	all := a.ContextBindings()
	a.helpCursor = 0
	if matchedBinding != nil {
		for i, b := range all {
			if b.Key == matchedBinding.Key && b.Description == matchedBinding.Description {
				a.helpCursor = i
				break
			}
		}
	}
}

// clearIssueListLayer clears marks, then the text filter, then the picker
// filter, one per call, and reports whether it cleared anything.
func (a *App) clearIssueListLayer() bool {
	switch {
	case a.issuesList.HasMarks():
		a.issuesList.ClearMarks()
	case a.issuesList.IsFiltered():
		a.issuesList.ClearFilter()
	case a.issuesList.IsPickerFiltered():
		a.issuesList.ClearPickerFilter()
	default:
		return false
	}
	return true
}

func (a *App) filteredHelpBindings() []Binding {
	bindings, _ := a.filteredHelpSections()
	return bindings
}

// filteredHelpSections returns the help bindings matching the filter, local
// first, and how many of them are local.
func (a *App) filteredHelpSections() ([]Binding, int) {
	local := a.filterHelp(boundOnly(a.localBindings()))
	return append(local, a.filterHelp(boundOnly(a.globalBindings()))...), len(local)
}

func (a *App) filterHelp(bindings []Binding) []Binding {
	if a.helpFilter == "" {
		return bindings
	}
	query := strings.ToLower(a.helpFilter)
	var result []Binding
	for _, b := range bindings {
		if strings.Contains(strings.ToLower(b.Key), query) ||
			strings.Contains(strings.ToLower(b.Description), query) {
			result = append(result, b)
		}
	}
	return result
}

func (a *App) handleFocusAction(action Action) (tea.Model, tea.Cmd, bool) {
	switch action { //nolint:exhaustive
	case ActSwitchPanel:
		if a.side == sideLeft {
			a.side = sideRight
		} else {
			a.side = sideLeft
		}
		a.updateFocusState()
		return a, nil, true

	case ActFocusRight:
		if a.side == sideLeft {
			if a.leftFocus == focusIssueTabs {
				a.leftFocus = focusIssues
				a.updateFocusState()
				return a, nil, true
			}
			if a.leftFocus == focusInfo {
				a.focusPane(focusDetailPane)
				return a, nil, true
			}
		}

	case ActFocusLeft:
		if a.side == sideLeft {
			if a.leftFocus == focusIssues {
				a.leftFocus = focusIssueTabs
				a.updateFocusState()
				return a, nil, true
			}
			if a.leftFocus == focusInfo {
				tab := a.infoPanel.ActiveTab()
				var cmd tea.Cmd
				if tab == views.InfoTabSubtasks || tab == views.InfoTabLinks {
					cmd = a.previewSelectedIssue()
				}
				a.leftFocus = focusIssues
				a.updateFocusState()
				return a, cmd, true
			}
		}
		if a.side == sideRight {
			a.side = sideLeft
			a.updateFocusState()
			return a, nil, true
		}

	case ActFocusDetail:
		a.focusPane(focusDetailPane)
		return a, nil, true

	case ActFocusIssues:
		a.focusPane(focusIssues)
		if sel := a.issuesList.SelectedIssue(); sel != nil {
			a.showCachedIssue(sel.Key)
		}
		return a, nil, true

	case ActFocusInfo, ActInfoTab:
		a.focusPane(focusInfo)
		return a, nil, true

	case ActFocusProj:
		a.focusPane(focusProjects)
		return a, nil, true

	case ActFocusIssueTabs:
		a.focusPane(focusIssueTabs)
		return a, nil, true
	}
	return nil, nil, false
}

func (a *App) handleTabAction(action Action) (tea.Model, tea.Cmd, bool) {
	switch action { //nolint:exhaustive
	case ActPrevTab:
		switch {
		case a.side == sideRight:
			a.detailView.PrevTab()
		case a.side == sideLeft && (a.leftFocus == focusIssues || a.leftFocus == focusIssueTabs):
			return a, a.switchIssueCollection(-1), true
		case a.side == sideLeft && a.leftFocus == focusInfo:
			a.infoPanel.PrevTab()
			return a, tea.Batch(a.previewForInfoTab(), a.infoPanel.MaybeChildrenRequest()), true
		}
		return a, nil, true

	case ActNextTab:
		switch {
		case a.side == sideRight:
			a.detailView.NextTab()
		case a.side == sideLeft && (a.leftFocus == focusIssues || a.leftFocus == focusIssueTabs):
			return a, a.switchIssueCollection(1), true
		case a.side == sideLeft && a.leftFocus == focusInfo:
			a.infoPanel.NextTab()
			return a, tea.Batch(a.previewForInfoTab(), a.infoPanel.MaybeChildrenRequest()), true
		}
		return a, nil, true

	case ActCloseJQLTab:
		if a.side == sideLeft && a.leftFocus == focusIssues && a.issuesList.IsJQLTab() {
			a.issuesList.RemoveJQLTab()
			a.ensureActiveIssueTabVisible()
			if !a.issuesList.HasCachedTab() {
				return a, a.fetchActiveTab(), true
			}
		}
		return a, nil, true

	case ActJQLSearch:
		history := LoadJQLHistory()
		prefill := ""
		if a.side == sideLeft && a.leftFocus == focusIssueTabs {
			prefill = a.activeTabJQL()
		}
		if prefill == "" && a.projectKey != "" {
			prefill = "project = " + a.projectKey + " AND "
		}
		a.jqlModal.Show(prefill, history)
		var cmds []tea.Cmd
		if a.jqlFields == nil {
			cmds = append(cmds, fetchJQLAutocompleteData(a.client))
		}
		return a, tea.Batch(cmds...), true

	case ActIssueLookup:
		return a, a.openIssueLookup(), true
	}
	return nil, nil, false
}

func (a *App) handleIssueAction(action Action) (tea.Model, tea.Cmd, bool) {
	switch action { //nolint:exhaustive
	case ActCopyTitle:
		return a, a.copyIssueLines(a.summaryLine, "issue"), true

	case ActCopyKey:
		if a.focusIs(focusProjects) {
			return a, a.copyProject(func(key string) string { return key }), true
		}
		return a, a.copyIssueLines(func(issue jira.Issue) string { return issue.Key }, "key"), true

	case ActCopyQuery:
		return a, a.copyTabQuery(func(jql string) string { return jql }), true

	case ActCopyContent:
		return a, a.copyIssueContent(), true

	case ActCopyMarkdownLink:
		return a, a.copyIssueLines(a.markdownLink, "Markdown link"), true

	case ActCopyURL:
		switch {
		case a.focusIs(focusProjects):
			return a, a.copyProject(a.issueURL), true
		case a.focusIs(focusIssueTabs):
			return a, a.copyTabQuery(a.searchURL), true
		}
		return a, a.copyIssueLines(func(issue jira.Issue) string { return a.issueURL(issue.Key) }, "URL"), true

	case ActCopyRows:
		return a, a.copyIssueRows(), true

	case ActBrowser:
		a.openIssuesInBrowser()
		return a, nil, true

	case ActTransition:
		return a, a.startTransition(), true

	case ActComments:
		cur := a.currentIssue()
		if cur == nil {
			return a, nil, true
		}
		a.side = sideRight
		a.detailView.SetActiveTab(views.TabComments)
		a.updateFocusState()
		if _, ok := a.issueCache[cur.Key]; !ok {
			return a, fetchIssueDetail(a.client, cur.Key), true
		}
		return a, nil, true

	case ActDuplicateIssue:
		if a.side == sideLeft && a.leftFocus == focusIssues {
			m, cmd := a.startDuplicateIssue()
			return m, cmd, true
		}
		return a, nil, true

	case ActCreateIssue:
		m, cmd := a.startCreateIssue()
		return m, cmd, true

	case ActDeleteLink:
		if a.onLinksTab() {
			a.confirmRemoveLink()
		}
		return a, nil, true

	case ActCreateSubtask:
		if a.canCreateSubtask() {
			m, cmd := a.startCreateSubtask()
			return m, cmd, true
		}
		return a, nil, true

	case ActNew:
		if a.onLinksTab() {
			return a, a.startAddLink(), true
		}
		if a.side == sideLeft && a.leftFocus == focusIssues && a.projectKey != "" {
			m, cmd := a.startCreateIssue()
			return m, cmd, true
		}
		cur := a.currentIssue()
		if cur == nil || a.side != sideRight || a.detailView.ActiveTab() != views.TabComments {
			return a, nil, true
		}
		a.editContext = editCtx{kind: editCommentNew, issueKey: cur.Key}
		return a, launchEditor("", ".md"), true

	case ActPriority:
		if cur := a.currentIssue(); cur != nil {
			*a.logFlag = true
			return a, fetchPriorities(a.client), true
		}
		return a, nil, true

	case ActAssignee:
		if cur := a.currentIssue(); cur != nil {
			*a.logFlag = true
			a.onSelect = a.makePersonSelectCallback(cur.Key, "assignee")
			if cached, ok := a.usersCache.get(a.projectKey); ok {
				m, cmd := a.handleUsersLoaded(usersLoadedMsg{users: cached, issueKey: cur.Key, projectKey: a.projectKey, fromCache: true})
				return m, cmd, true
			}
			return a, fetchUsers(a.client, a.projectKey, cur.Key, a.referenceCacheVersion), true
		}
		return a, nil, true

	case ActRefresh:
		if a.previewKey != "" {
			delete(a.issueCache, a.previewKey)
			delete(a.childrenCache, a.previewKey)
			*a.logFlag = true
			cmds := []tea.Cmd{fetchIssueDetail(a.client, a.previewKey)}
			if a.isCloud {
				key := a.previewKey
				cmds = append(cmds, func() tea.Msg { return views.ChildrenRequestMsg{Key: key} })
			}
			return a, tea.Batch(cmds...), true
		}
		return a, nil, true

	case ActRefreshAll:
		a.invalidateReferenceCaches()
		return a, a.fetchActiveTab(), true
	}
	return nil, nil, false
}

func (a *App) startDuplicateIssue() (tea.Model, tea.Cmd) {
	source := a.currentIssue()
	if source == nil || a.projectKey == "" {
		return a, nil
	}
	a.createCtx = createCtx{
		intent:        true,
		projectKey:    a.projectKey,
		projectID:     a.projectID,
		duplicateFrom: source,
	}
	*a.logFlag = true
	return a, fetchIssueTypes(a.client, a.projectID)
}

// canCreateSubtask reports whether a subtask can be created for the parent under
// the cursor on the active surface (issues list or info-panel Sub tab). Subtasks
// and epics (hierarchyLevel > 0) are excluded; an unknown issue type is allowed
// and validated by the API. The board project is irrelevant: the subtask follows
// its parent's project.
func (a *App) canCreateSubtask() bool {
	parent := a.currentSubtaskParent()
	if parent == nil {
		return false
	}
	if parent.IssueType != nil && (parent.IssueType.Subtask || parent.IssueType.HierarchyLevel > 0) {
		return false
	}
	return true
}

// currentSubtaskParent resolves the parent issue under the cursor for the active
// surface: the selected issue when the issues list is focused, or the selected
// Sub-tab child when the info panel is focused. Returns nil when no valid parent
// is selectable. Gate and startCreateSubtask share it so they never diverge.
func (a *App) currentSubtaskParent() *jira.Issue {
	if a.side != sideLeft {
		return nil
	}
	switch a.leftFocus {
	case focusIssues:
		return a.currentIssue()
	case focusInfo:
		return a.infoPanel.SelectedSubtaskIssue()
	default:
		return nil
	}
}

func (a *App) startCreateSubtask() (tea.Model, tea.Cmd) {
	parent := a.currentSubtaskParent()
	if parent == nil {
		return a, nil
	}

	// A subtask lives in its parent's project, which may differ from the board
	// (cross-project JQL tab). Derive it from the parent, not the board.
	projectKey := projectKeyFromIssueKey(parent.Key)
	projectID, ok := a.resolveProjectID(projectKey)
	if !ok {
		a.statusPanel.SetError("Cannot create subtask in " + projectKey + ": project not found")
		return a, nil
	}

	a.createCtx = createCtx{
		intent:      true,
		projectKey:  projectKey,
		projectID:   projectID,
		parentKey:   parent.Key,
		parentLabel: issueLabel(parent),
		subtask:     true,
	}
	*a.logFlag = true
	return a, fetchIssueTypes(a.client, projectID)
}

// projectKeyFromIssueKey returns the project key prefix of an issue key
// ("PROJ" from "PROJ-123"). Jira project keys contain no hyphen, so the key is
// everything before the last hyphen.
func projectKeyFromIssueKey(issueKey string) string {
	if i := strings.LastIndex(issueKey, "-"); i > 0 {
		return issueKey[:i]
	}
	return issueKey
}

// resolveProjectID maps a project key to its numeric ID via the loaded project
// list. The cloud issue-type endpoint requires the ID, not the key.
func (a *App) resolveProjectID(projectKey string) (string, bool) {
	for _, p := range a.projectList.AllProjects() {
		if p.Key == projectKey {
			return p.ID, true
		}
	}
	return "", false
}

func (a *App) startCreateIssue() (tea.Model, tea.Cmd) {
	if a.projectKey == "" {
		return a, nil
	}
	a.createCtx = createCtx{
		intent:     true,
		projectKey: a.projectKey,
		projectID:  a.projectID,
	}
	if epic := a.childrenViewEpic(); epic != nil {
		a.createCtx.parentKey = epic.Key
		a.createCtx.parentLabel = issueLabel(epic)
	}
	*a.logFlag = true
	return a, fetchIssueTypes(a.client, a.projectID)
}

// childrenViewEpic returns the epic whose children the active hierarchy tab
// lists, or nil on any other tab. A standard issue's children are subtasks,
// which the subtask flow creates.
func (a *App) childrenViewEpic() *jira.Issue {
	if !a.issuesList.IsHierarchyTab() {
		return nil
	}
	stack := a.issuesList.HierarchyStack()
	if stack == nil || stack.Depth() == 0 {
		return nil
	}
	top := stack.Peek()
	if top.Source != navstack.SourceFromList {
		return nil
	}
	parent := a.issueCache[top.ParentKey]
	for i := range top.Issues {
		if top.Issues[i].Key == top.ParentKey {
			parent = &top.Issues[i]
			break
		}
	}
	if parent == nil || parent.IssueType == nil || parent.IssueType.HierarchyLevel < 1 {
		return nil
	}
	return parent
}

func issueLabel(iss *jira.Issue) string {
	if iss.Summary == "" {
		return iss.Key
	}
	return iss.Key + " " + iss.Summary
}

// startTransition fetches the transitions of the marked issues, or else of
// the current issue.
func (a *App) startTransition() tea.Cmd {
	if a.side != sideLeft || (a.leftFocus != focusIssues && a.leftFocus != focusInfo) {
		return nil
	}
	if a.leftFocus == focusIssues && a.issuesList.HasMarks() {
		marked := a.issuesList.MarkedIssues()
		keys := make([]string, len(marked))
		for i, issue := range marked {
			keys[i] = issue.Key
		}
		*a.logFlag = true
		return fetchBulkTransitions(a.client, keys)
	}
	cur := a.currentIssue()
	if cur == nil {
		return nil
	}
	*a.logFlag = true
	return fetchTransitions(a.client, cur.Key)
}

func (a *App) isMarkingKey(key string) bool {
	if a.markedIssues() == nil {
		return false
	}
	switch a.keymap.Match(key) { //nolint:exhaustive
	case ActSelect, ActVisualSelect, ActCopyTitle, ActCopyKey, ActCopyContent, ActCopyMarkdownLink, ActCopyURL,
		ActCopyRows, ActBrowser, ActTransition, ActFocusLeft:
		return true
	}
	return false
}

// markedIssues returns the marked issues while the Issues panel has focus.
func (a *App) markedIssues() []jira.Issue {
	if a.side != sideLeft || a.leftFocus != focusIssues {
		return nil
	}
	return a.issuesList.MarkedIssues()
}

func (a *App) summaryLine(issue jira.Issue) string {
	return issue.Key + " " + a.cfg.Sanitize.Apply(issue.Summary)
}

func (a *App) markdownLink(issue jira.Issue) string {
	return fmt.Sprintf("[%s %s](%s)", issue.Key, a.cfg.Sanitize.Apply(issue.Summary), a.issueURL(issue.Key))
}

// copyIssueLines copies one formatted line per marked issue and clears the
// marks, or else copies the current issue.
func (a *App) copyIssueLines(format func(jira.Issue) string, noun string) tea.Cmd {
	if !a.onIssuePane() {
		return nil
	}
	if marked := a.markedIssues(); marked != nil {
		lines := make([]string, len(marked))
		for i, issue := range marked {
			lines[i] = format(issue)
		}
		a.issuesList.ClearMarks()
		a.helpBar.SetStatusMsg("Copied " + countOf(len(marked), noun))
		return copyToClipboard(strings.Join(lines, "\n"))
	}
	if cur := a.currentIssue(); cur != nil {
		return a.copyIssueText(format(*cur))
	}
	return nil
}

// focusIs reports whether the given left pane has focus.
func (a *App) focusIs(pane focusPanel) bool {
	return a.side == sideLeft && a.leftFocus == pane
}

func (a *App) searchURL(jql string) string {
	return a.cfg.Jira.Host + "/issues/?jql=" + url.QueryEscape(jql)
}

// onIssuePane reports whether the Issues, Issue info, or Issue details pane
// has focus, the panes whose actions target the current issue.
func (a *App) onIssuePane() bool {
	return a.side == sideRight || a.focusIs(focusIssues) || a.focusIs(focusInfo)
}

// copyProject copies the active project's key, formatted by format.
func (a *App) copyProject(format func(key string) string) tea.Cmd {
	if a.projectKey == "" {
		a.helpBar.SetStatusMsg("No project selected")
		return nil
	}
	return a.copyIssueText(format(a.projectKey))
}

// copyTabQuery copies the active issue tab's JQL, formatted by format, while
// the Issue tabs pane has focus.
func (a *App) copyTabQuery(format func(jql string) string) tea.Cmd {
	if !a.focusIs(focusIssueTabs) {
		return nil
	}
	jql := a.activeTabJQL()
	if jql == "" {
		a.helpBar.SetStatusMsg("This tab has no JQL query")
		return nil
	}
	return a.copyIssueText(format(jql))
}

// issueContent renders an issue as a Markdown heading with its key and
// summary, followed by its description when it has one.
func (a *App) issueContent(issue jira.Issue) (string, error) {
	heading := "# " + a.summaryLine(issue)
	md := issue.Description
	if issue.DescriptionADF != nil {
		var err error
		if md, _, err = a.converter.ToMarkdown(issue.DescriptionADF); err != nil {
			return "", err
		}
	}
	if md = strings.TrimSpace(md); md == "" {
		return heading, nil
	}
	return heading + "\n\n" + md, nil
}

// copyIssueContent copies each marked issue's heading and description as
// Markdown, separated by a blank line and clearing the marks, or else the
// current issue's.
func (a *App) copyIssueContent() tea.Cmd {
	if !a.onIssuePane() {
		return nil
	}
	marked := a.markedIssues()
	issues := marked
	if issues == nil {
		cur := a.currentIssue()
		if cur == nil {
			return nil
		}
		issues = []jira.Issue{*cur}
	}
	blocks := make([]string, len(issues))
	for i, issue := range issues {
		block, err := a.issueContent(issue)
		if err != nil {
			a.statusPanel.SetError("convert description: " + err.Error())
			return nil
		}
		blocks[i] = block
	}
	if marked != nil {
		a.issuesList.ClearMarks()
	}
	a.helpBar.SetStatusMsg("Copied " + countOf(len(blocks), "issue"))
	return copyToClipboard(strings.Join(blocks, "\n\n"))
}

// copyIssueRows copies the marked issue rows, or else the selected row, as
// padded plain text.
func (a *App) copyIssueRows() tea.Cmd {
	if a.side != sideLeft || a.leftFocus != focusIssues {
		return nil
	}
	if marked := a.markedIssues(); marked != nil {
		text := a.issuesList.MarkedRowsText()
		a.issuesList.ClearMarks()
		a.helpBar.SetStatusMsg("Copied " + countOf(len(marked), "issue row"))
		return copyToClipboard(text)
	}
	if row := a.issuesList.SelectedRowText(); row != "" {
		a.helpBar.SetStatusMsg("Copied " + countOf(1, "issue row"))
		return copyToClipboard(row)
	}
	return nil
}

const maxBrowserTabsWithoutConfirm = 10

// openIssuesInBrowser opens each marked issue in its own tab, asking first
// above maxBrowserTabsWithoutConfirm, or else opens the current issue.
func (a *App) openIssuesInBrowser() {
	marked := a.markedIssues()
	if marked == nil {
		if cur := a.currentIssue(); cur != nil {
			openBrowser(a.issueURL(cur.Key))
		}
		return
	}
	urls := make([]string, len(marked))
	for i, issue := range marked {
		urls[i] = a.issueURL(issue.Key)
	}
	open := func() tea.Cmd {
		for _, url := range urls {
			openBrowser(url)
		}
		a.issuesList.ClearMarks()
		a.helpBar.SetStatusMsg("Opened " + countOf(len(urls), "issue"))
		return nil
	}
	if len(urls) <= maxBrowserTabsWithoutConfirm {
		open()
		return
	}
	a.confirm(fmt.Sprintf("Open %d browser tabs?", len(urls)), open)
}

func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (a *App) handleActionSelect() (tea.Model, tea.Cmd) {
	if a.side == sideLeft && a.leftFocus == focusIssues {
		a.issuesList.ToggleMark()
		return a, nil
	}
	if cmd, ok := a.showChildren(); ok {
		return a, cmd
	}
	switch {
	case a.side == sideLeft && a.leftFocus == focusIssues:
		return a.openIssueDetail()
	case a.side == sideLeft && a.leftFocus == focusInfo:
		if a.infoPanel.ActiveTab() == views.InfoTabFields {
			if sel := a.issuesList.SelectedIssue(); sel != nil {
				return a.editInfoField(sel)
			}
			return a, nil
		}
		return a.navigateToLinkedIssue()
	case a.side == sideLeft && a.leftFocus == focusProjects:
		return a.openProject()
	}
	return nil, nil
}

func (a *App) handleActionOpen() (tea.Model, tea.Cmd) {
	switch {
	case a.side == sideLeft && a.leftFocus == focusIssues:
		return a.openIssueDetail()
	case a.side == sideLeft && a.leftFocus == focusInfo:
		if a.infoPanel.ActiveTab() == views.InfoTabFields {
			if sel := a.issuesList.SelectedIssue(); sel != nil {
				return a.editInfoField(sel)
			}
			return a, nil
		}
		return a.openLinkedIssueDetail()
	case a.side == sideLeft && a.leftFocus == focusProjects:
		return a.openProject()
	}
	return nil, nil
}

func (a *App) openIssueDetail() (tea.Model, tea.Cmd) {
	if sel := a.issuesList.SelectedIssue(); sel != nil {
		if a.maximized && a.maximizedPane == focusIssues {
			a.maximizedPane = focusDetailPane
			a.updateFocusHints()
		}
		a.side = sideRight
		a.updateFocusState()
		return a, fetchIssueDetail(a.client, sel.Key)
	}
	return a, nil
}

func (a *App) openProject() (tea.Model, tea.Cmd) {
	a.focusPane(focusProjects)
	a.openProjectPicker()
	return a, nil
}

func (a *App) openLinkedIssueDetail() (tea.Model, tea.Cmd) {
	key := a.infoPanelSelectedKey()
	if key == "" {
		return a, nil
	}
	a.side = sideRight
	a.updateFocusState()
	a.showCachedIssue(key)
	return a, fetchIssueDetail(a.client, key)
}

func (a *App) navigateToLinkedIssue() (tea.Model, tea.Cmd) {
	key := a.infoPanelSelectedKey()
	if key == "" {
		return a, nil
	}
	if tab, found := a.issuesList.FindInAnyTab(key); found {
		if tab != a.issuesList.GetTabIndex() {
			a.setIssueTabIndex(tab)
		}
	} else if cached, ok := a.issueCache[key]; ok {
		a.issuesList.InjectIssue(*cached)
		a.setIssueTabIndex(a.issuesList.FirstTabIndex())
	}
	a.issuesList.SelectByKey(key)
	a.leftFocus = focusIssues
	a.updateFocusState()
	a.showCachedIssue(key)
	return a, fetchIssueDetail(a.client, key)
}

// infoPanelSelectedKey returns the issue key under cursor in Lnk/Sub tabs, or ""
func (a *App) infoPanelSelectedKey() string {
	if key := a.infoPanel.SelectedLinkKey(); key != "" {
		return key
	}
	return a.infoPanel.SelectedSubtaskKey()
}

// handleActionURLPicker shows the URL picker modal
func (a *App) handleActionURLPicker() (tea.Model, tea.Cmd) {
	if cur := a.currentIssue(); cur != nil {
		groups := views.ExtractURLs(cur, a.cfg.Jira.Host)
		if len(groups) > 0 {
			var items []components.ModalItem
			for i, g := range groups {
				if i > 0 || len(groups) > 1 {
					items = append(items, components.ModalItem{Label: g.Section, Separator: true})
				}
				for _, u := range g.URLs {
					display := strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
					if key := a.extractIssueKey(u); key != "" {
						items = append(items, components.ModalItem{ID: u, Label: key + " " + display, Internal: true})
					} else {
						items = append(items, components.ModalItem{ID: u, Label: display})
					}
				}
			}
			a.onSelect = func(item components.ModalItem) tea.Cmd {
				id := item.ID
				if strings.HasPrefix(id, "http") {
					if issueKey := a.extractIssueKey(id); issueKey != "" {
						a.navigateToIssue(issueKey)
						return nil
					}
					openBrowser(id)
				}
				return nil
			}
			a.modal.Show("URLs", items)
		}
	}
	return a, nil
}

// handleActionEdit dispatches context-aware editing
func (a *App) handleActionEdit() (tea.Model, tea.Cmd) {
	cur := a.currentIssue()
	if cur == nil {
		return a, nil
	}
	if a.side == sideLeft && a.leftFocus == focusIssues {
		return a.startEditIssue(cur.Key)
	}
	if a.side == sideLeft && a.leftFocus == focusInfo {
		if a.infoPanel.ActiveTab() == views.InfoTabFields {
			// Fields tab shows the main list issue's fields; edit those.
			if sel := a.issuesList.SelectedIssue(); sel != nil {
				return a.editInfoField(sel)
			}
			return a, nil
		}
		// Sub or Lnk tab: edit the previewed issue's summary.
		a.inputModal.Show("Edit Summary", cur.Summary)
		a.editContext = editCtx{kind: editSummary, issueKey: cur.Key}
		return a, nil
	}
	if a.side == sideRight && a.detailView.ActiveTab() == views.TabComments {
		cmt := a.detailView.SelectedComment()
		if cmt == nil {
			return a, nil
		}
		md := ""
		var convState any
		if cmt.BodyADF != nil {
			var err error
			md, convState, err = a.converter.ToMarkdown(cmt.BodyADF)
			if err != nil {
				a.statusPanel.SetError("convert comment: " + err.Error())
				return a, nil
			}
		} else if cmt.Body != "" {
			md = cmt.Body
		}
		a.editContext = editCtx{kind: editCommentMod, issueKey: cur.Key, commentID: cmt.ID, converterState: convState}
		return a, launchEditor(md, ".md")
	}
	if a.side == sideRight {
		return a.startEditIssue(cur.Key)
	}
	return a, nil
}

func (a *App) handleActionCopyBranchName() (tea.Model, tea.Cmd) {
	if a.side == sideLeft && a.leftFocus != focusIssues && a.leftFocus != focusInfo {
		return a, nil
	}
	cur := a.currentIssue()
	if cur == nil {
		return a, nil
	}
	name := a.branchName(cur)
	a.helpBar.SetStatusMsg("Copied branch name: " + name)
	return a, copyToClipboard(name)
}

func (a *App) branchName(sel *jira.Issue) string {
	parts := strings.SplitN(strings.ToLower(sel.Key), "-", 2)
	projKey := parts[0]
	number := ""
	if len(parts) > 1 {
		number = parts[1]
	}
	typeName := ""
	if sel.IssueType != nil {
		typeName = sel.IssueType.Name
	}
	if a.cfg.Git.AsciiOnly {
		typeName = ascii.Convert(typeName)
	}
	parentKey := ""
	if sel.Parent != nil {
		parentKey = strings.ToLower(sel.Parent.Key)
	}
	data := git.BranchTemplateData{
		Key:        strings.ToLower(sel.Key),
		ProjectKey: projKey,
		Number:     number,
		Summary:    git.SanitizeSummary(sel.Summary, a.cfg.Git.AsciiOnly),
		Type:       typeName,
		ParentKey:  parentKey,
	}
	tmplStr := ""
	for _, r := range a.cfg.Git.BranchFormat {
		if r.When.Type == "*" || strings.EqualFold(r.When.Type, typeName) {
			tmplStr = r.Template
			break
		}
	}
	return git.GenerateBranchName(data, tmplStr)
}

// handleActionSearch opens the search bar; body search applies to the Issues
// list only and also matches descriptions.
func (a *App) handleActionSearch(body bool) (tea.Model, tea.Cmd) {
	inIssues := a.side == sideLeft && a.leftFocus == focusIssues
	if body && !inIssues {
		return a, nil
	}
	if inIssues {
		a.issuesList.SetFilterBody(body)
	}
	a.searchBar.ActivateWithPrefix(views.FilterPrefix(body))
	return a, nil
}

// resolveKeySequence holds the first key of a multi-key binding such as "gg"
// and returns the completed sequence as one key. A key that completes no bound
// sequence cancels it and is otherwise ignored.
func (a *App) resolveKeySequence(m tea.Msg) (tea.Msg, bool) {
	msg, ok := m.(tea.KeyPressMsg)
	if !ok || a.showHelp && a.helpSearching {
		return m, false
	}
	key := keyname.Of(msg)
	if pending := a.pendingKey; pending != "" {
		a.pendingKey = ""
		seq := pending + key
		if a.keymap.Match(seq) != "" || slices.ContainsFunc(a.sequenceHints(pending), func(h Binding) bool { return h.Key == key }) {
			return tea.KeyPressMsg{Code: tea.KeyExtended, Text: seq}, false
		}
		return msg, true
	}
	if keyname.IsText(msg) && !a.isCustomCommandKey(key) && a.keymap.IsSequencePrefix(key) && len(a.sequenceHints(key)) > 0 {
		a.pendingKey = key
		return msg, true
	}
	return msg, false
}

func (a *App) isCustomCommandKey(key string) bool {
	for _, rc := range a.customCmds {
		if rc.Key == key {
			return true
		}
	}
	return false
}
