package tui

import (
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nikbrunner/lazyjira/pkg/config"
	"github.com/nikbrunner/lazyjira/pkg/jira"
	"github.com/nikbrunner/lazyjira/pkg/tui/components"
)

// handleIssuesLoaded processes newly fetched issues
func (a *App) handleIssuesLoaded(msg issuesLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.limit > 0 && msg.limit < a.issuesList.LoadLimit(msg.tab) {
		return a, nil
	}
	a.statusPanel.SetError("")
	*a.logFlag = false
	a.statusPanel.SetOnline(true)
	a.issuesList.SetIssuesForTab(msg.tab, msg.issues)
	a.issuesList.SetTabPageInfo(msg.tab, msg.total, msg.hasMore)

	var cmds []tea.Cmd
	if msg.tab == a.issuesList.GetTabIndex() {
		a.issuesList.SetIssues(msg.issues)
		cmds = append(cmds, a.prefetchChanged(msg.issues)...)
	}
	if msg.tab == a.issuesList.GetTabIndex() {
		if a.issuesList.SelectedIssue() == nil {
			a.clearIssuePreview()
		} else if cmd := a.previewSelectedIssue(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if a.gitDetectedKey != "" {
		detectedKey := a.gitDetectedKey
		projectKey, _, _ := strings.Cut(detectedKey, "-")
		if !strings.EqualFold(projectKey, a.projectKey) {
			projects := a.projectList.AllProjects()
			for _, p := range projects {
				if strings.EqualFold(p.Key, projectKey) {
					if cmd := a.selectProject(&p); cmd != nil {
						cmds = append(cmds, cmd)
					}
					cmds = append(cmds, a.fetchActiveTab())
					a.gitDetectedKey = ""
					return a, tea.Batch(cmds...)
				}
			}
		}
		switch {
		case a.issuesList.SelectByKey(detectedKey):
			cmds = append(cmds, a.previewSelectedIssue(), fetchIssueDetail(a.client, detectedKey))
			a.gitDetectedKey = ""
		case a.issuesList.GetTabIndex() != a.issuesList.FirstTabIndex():
			a.setIssueTabIndex(a.issuesList.FirstTabIndex())
			cmds = append(cmds, a.fetchActiveTab())
		default:
			a.gitDetectedKey = ""
		}
	}
	return a, tea.Batch(cmds...)
}

// handleIssueDetailLoaded applies a freshly fetched issue. DetailView follows
// previewKey; InfoPanel follows the list selection so its tab and cursor are
// preserved when a preview of another issue arrives.
func (a *App) handleIssueDetailLoaded(msg issueDetailLoadedMsg) (tea.Model, tea.Cmd) {
	a.statusPanel.SetError("")
	*a.logFlag = false
	a.statusPanel.SetOnline(true)
	a.issueCache[msg.issue.Key] = msg.issue
	if a.previewKey == "" || a.previewKey == msg.issue.Key {
		a.detailView.UpdateIssueData(msg.issue)
	}
	if sel := a.issuesList.SelectedIssue(); sel != nil && sel.Key == msg.issue.Key {
		a.infoPanel.SetIssue(msg.issue)
	}
	a.issuesList.PatchIssue(msg.issue)

	return a, a.prefetchRelated(msg.issue)
}

// prefetchChanged fetches the full data of issues that are not cached yet or
// were updated in Jira since they were cached.
func (a *App) prefetchChanged(issues []jira.Issue) []tea.Cmd {
	var cmds []tea.Cmd
	for _, issue := range issues {
		if cached, ok := a.issueCache[issue.Key]; ok && cached != nil && !issue.Updated.After(cached.Updated) {
			continue
		}
		cmds = append(cmds, prefetchIssue(a.client, issue.Key))
	}
	return cmds
}

// handleIssuePrefetched caches prefetched issue data silently
func (a *App) handleIssuePrefetched(msg issuePrefetchedMsg) (tea.Model, tea.Cmd) {
	if msg.issue == nil {
		return a, nil
	}
	a.issueCache[msg.issue.Key] = msg.issue
	if sel := a.issuesList.SelectedIssue(); sel != nil && sel.Key == msg.issue.Key {
		if a.detailView.IssueKey() == "" || a.detailView.IssueKey() == msg.issue.Key {
			a.detailView.UpdateIssueData(msg.issue)
		}
		if a.infoPanel.IssueKey() == "" || a.infoPanel.IssueKey() == msg.issue.Key {
			a.infoPanel.SetIssue(msg.issue)
		}
	}
	return a, nil
}

// handleTransitionDone re-fetches data after a transition
func (a *App) handleTransitionDone() (tea.Model, tea.Cmd) {
	sel := a.issuesList.SelectedIssue()
	if sel == nil {
		return a, nil
	}
	return a, tea.Batch(
		fetchIssueDetail(a.client, sel.Key),
		a.fetchActiveTab(),
	)
}

// noResolutionID marks the picker entry that transitions without a
// resolution.
const noResolutionID = "no-resolution"

// showResolutionPicker offers the resolution options a transition carries.
// The skip entry appears only when Jira does not require a resolution.
func (a *App) showResolutionPicker(title string, resolutions []jira.Resolution, required bool, run func(resolutionID string) tea.Cmd) {
	var items []components.ModalItem
	if !required {
		items = append(items, components.ModalItem{ID: noResolutionID, Label: "No resolution"})
	}
	for _, r := range resolutions {
		items = append(items, components.ModalItem{ID: r.ID, Label: r.Name})
	}
	a.onSelect = func(item components.ModalItem) tea.Cmd {
		if item.ID == noResolutionID {
			return run("")
		}
		return run(item.ID)
	}
	a.modal.Show(title, items)
}

// handleTransitionsLoaded shows the transition picker modal
func (a *App) handleTransitionsLoaded(msg transitionsLoadedMsg) (tea.Model, tea.Cmd) {
	if len(msg.transitions) == 0 {
		return a, nil
	}
	var items []components.ModalItem
	for _, t := range msg.transitions {
		label := t.Name
		hint := ""
		if t.To != nil {
			label += " → " + t.To.Name
			hint = t.To.Description
		}
		items = append(items, components.ModalItem{ID: t.ID, Label: label, Hint: hint})
	}
	issueKey := msg.issueKey
	transitions := msg.transitions
	a.onSelect = func(item components.ModalItem) tea.Cmd {
		for _, t := range transitions {
			if t.ID != item.ID {
				continue
			}
			if len(t.Resolutions) > 0 {
				a.showResolutionPicker("Resolution: "+issueKey, t.Resolutions, t.ResolutionRequired, func(resolutionID string) tea.Cmd {
					return doTransition(a.client, issueKey, t.ID, resolutionID)
				})
				return nil
			}
			return doTransition(a.client, issueKey, t.ID, "")
		}
		return nil
	}
	a.modal.Show("Transition: "+issueKey, items)
	return a, nil
}

// handleBulkTransitionsLoaded shows the target statuses every marked issue
// can reach. Each issue moves through its own transition to that status.
func (a *App) handleBulkTransitionsLoaded(msg bulkTransitionsLoadedMsg) (tea.Model, tea.Cmd) {
	if len(msg.keys) == 0 {
		return a, nil
	}
	targets := make(map[string][]issueTransition)
	// pickerOptions holds the resolutions one target offers, taken from the
	// first issue whose transition to it lists any.
	pickerOptions := make(map[string][]jira.Resolution)
	pickerRequired := make(map[string]bool)
	var items []components.ModalItem
	for _, t := range msg.transitions[msg.keys[0]] {
		if t.To == nil || targets[t.To.ID] != nil {
			continue
		}
		var perIssue []issueTransition
		var options []jira.Resolution
		required := false
		for _, key := range msg.keys {
			own, ok := transitionTo(msg.transitions[key], t.To.ID)
			if !ok {
				perIssue = nil
				break
			}
			accepts := len(own.Resolutions) > 0
			perIssue = append(perIssue, issueTransition{key: key, transitionID: own.ID, acceptsResolution: accepts})
			if accepts && options == nil {
				options = own.Resolutions
			}
			required = required || own.ResolutionRequired
		}
		if perIssue == nil {
			continue
		}
		targets[t.To.ID] = perIssue
		pickerOptions[t.To.ID] = options
		pickerRequired[t.To.ID] = required
		items = append(items, components.ModalItem{ID: t.To.ID, Label: "→ " + t.To.Name, Hint: t.To.Description})
	}
	if len(items) == 0 {
		a.helpBar.SetStatusMsg(fmt.Sprintf("No transition common to the %d marked issues", len(msg.keys)))
		return a, nil
	}
	a.onSelect = func(item components.ModalItem) tea.Cmd {
		target := targets[item.ID]
		if options := pickerOptions[item.ID]; len(options) > 0 {
			a.showResolutionPicker("Resolution", options, pickerRequired[item.ID], func(resolutionID string) tea.Cmd {
				return doBulkTransition(a.client, target, resolutionID)
			})
			return nil
		}
		return doBulkTransition(a.client, target, "")
	}
	a.modal.Show("Transition "+countIssues(len(msg.keys)), items)
	return a, nil
}

func transitionTo(transitions []jira.Transition, statusID string) (jira.Transition, bool) {
	for _, t := range transitions {
		if t.To != nil && t.To.ID == statusID {
			return t, true
		}
	}
	return jira.Transition{}, false
}

// handleBulkTransitionDone leaves only the issues whose transition failed
// marked, reports the failures, and re-fetches data.
func (a *App) handleBulkTransitionDone(msg bulkTransitionDoneMsg) (tea.Model, tea.Cmd) {
	_, refresh := a.handleTransitionDone()
	a.issuesList.SetMarks(msg.failed)
	if msg.err != nil {
		return a, tea.Batch(refresh, func() tea.Msg { return errorMsg{err: msg.err} })
	}
	a.helpBar.SetStatusMsg("Transitioned " + countIssues(msg.count))
	return a, refresh
}

func countIssues(n int) string {
	if n == 1 {
		return "1 issue"
	}
	return fmt.Sprintf("%d issues", n)
}

// handlePrioritiesLoaded shows the priority picker modal
func (a *App) handlePrioritiesLoaded(msg prioritiesLoadedMsg) (tea.Model, tea.Cmd) {
	if len(msg.priorities) == 0 {
		return a, nil
	}
	var items []components.ModalItem
	for _, p := range msg.priorities {
		items = append(items, components.ModalItem{ID: p.ID, Label: p.Name})
	}
	if a.onSelect == nil {
		a.onSelect = func(item components.ModalItem) tea.Cmd {
			if sel := a.issuesList.SelectedIssue(); sel != nil {
				a.optimisticFieldUpdate(sel.Key, fldPriority, &jira.Priority{ID: item.ID, Name: item.Label})
				return updateIssueField(a.client, sel.Key, fldPriority, map[string]string{"id": item.ID})
			}
			return nil
		}
	}
	a.modal.Show("Priority", items)
	return a, nil
}

// handleUsersLoaded shows the assignee/reporter picker modal
func (a *App) handleUsersLoaded(msg usersLoadedMsg) (tea.Model, tea.Cmd) {
	projectKey := msg.projectKey
	if projectKey == "" {
		projectKey = a.projectKey
	}
	if projectKey != "" && !msg.fromCache && msg.cacheVersion == a.referenceCacheVersion {
		a.usersCache.set(projectKey, msg.users)
	}
	if msg.issueKey == "" {
		return a, nil
	}
	if msg.issueKey == createUsersSentinel {
		if a.onChecklist != nil {
			a.modal.ShowChecklist("Select users", a.buildUserItems(msg.users), nil)
			return a, nil
		}
		return a.showCreateUserPicker(msg.users)
	}
	sel := a.issuesList.SelectedIssue()
	if sel == nil {
		return a, nil
	}
	currentAssigneeID := ""
	if sel.Assignee != nil {
		currentAssigneeID = sel.Assignee.AccountID
	}

	myAccountID := ""
	if a.currentUser != nil {
		myAccountID = a.currentUser.AccountID
	}

	var items []components.ModalItem

	if a.currentUser != nil {
		meLabel := a.currentUser.DisplayName + " (me)"
		meFound := false
		for _, u := range msg.users {
			if u.AccountID == myAccountID {
				items = append(items, components.ModalItem{ID: u.AccountID, Label: meLabel, Active: u.AccountID == currentAssigneeID})
				meFound = true
				break
			}
		}
		if !meFound {
			items = append(items, components.ModalItem{ID: a.currentUser.AccountID, Label: meLabel, Active: a.currentUser.AccountID == currentAssigneeID})
		}
	}

	items = append(items, components.ModalItem{ID: "", Label: "None", Active: currentAssigneeID == ""})

	for _, u := range msg.users {
		if u.AccountID == myAccountID {
			continue
		}
		items = append(items, components.ModalItem{ID: u.AccountID, Label: u.DisplayName, Active: u.AccountID == currentAssigneeID})
	}

	a.modal.Show("Assignee: "+sel.Key, items)
	return a, nil
}

func (a *App) invalidateSprintFetch() {
	a.sprintFetchID++
	if a.sprintLoadingModalID != 0 && a.modal.IsVisible() && a.modal.Generation() == a.sprintLoadingModalID {
		a.modal.Hide()
	}
	a.sprintLoadingID = 0
	a.sprintLoadingModalID = 0
}

func (a *App) invalidateInFlight() {
	a.parentEpoch++
	a.childrenEpoch++
	a.previewEpoch++
	a.pendingWalk = pendingWalk{}
}

func (a *App) handleSprintsLoaded(msg sprintsLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.target.requestID != a.sprintFetchID || msg.target.requestID != a.sprintLoadingID {
		return a, nil
	}
	if msg.target.cacheVersion != a.referenceCacheVersion {
		a.invalidateSprintFetch()
		return a, nil
	}
	if msg.fromCache {
		if a.modal.IsVisible() {
			a.sprintLoadingID = 0
			return a, nil
		}
	} else if !a.modal.IsVisible() || msg.target.modalID != a.sprintLoadingModalID || a.modal.Generation() != msg.target.modalID {
		a.sprintFetchID++
		a.sprintLoadingID = 0
		a.sprintLoadingModalID = 0
		return a, nil
	}
	if a.onSelect != nil {
		a.invalidateSprintFetch()
		return a, nil
	}
	if msg.target.createForm {
		if !a.createForm.IsVisible() {
			a.invalidateSprintFetch()
			return a, nil
		}
	} else if selected := a.issuesList.SelectedIssue(); selected == nil || selected.Key != msg.target.issueKey {
		a.invalidateSprintFetch()
		return a, nil
	}
	if msg.boardsLoaded {
		a.boardsCache.set("all", msg.boards)
	}
	a.sprintLoadingID = 0
	a.sprintLoadingModalID = 0
	a.onSelect = nil
	if msg.err != nil {
		if msg.target.createForm {
			a.modal.Hide()
			a.createForm.Resume()
			a.createForm.SetError(msg.err.Error())
			a.statusPanel.SetError(msg.err.Error())
			return a, nil
		}
		a.statusPanel.SetError(msg.err.Error())
		a.modal.ShowError("Sprint picker", []components.ModalItem{{Label: msg.err.Error()}})
		return a, nil
	}
	if !msg.fromCache && msg.target.cacheVersion == a.referenceCacheVersion {
		a.sprintsCache.set("all", msg.options)
	}

	issueKey := msg.target.issueKey
	currentSprintID := 0
	if cached := a.issueCache[issueKey]; cached != nil && cached.Sprint != nil {
		currentSprintID = cached.Sprint.ID
	} else if selected := a.issuesList.SelectedIssue(); selected != nil && selected.Key == issueKey && selected.Sprint != nil {
		currentSprintID = selected.Sprint.ID
	}

	items := []components.ModalItem{{ID: "0", Label: "None", Active: currentSprintID == 0}}
	sprintsByID := make(map[string]jira.Sprint, len(msg.options))
	for _, option := range msg.options {
		sprint := option.sprint
		if strings.EqualFold(sprint.State, "closed") {
			continue
		}
		label := sprint.Name
		if strings.EqualFold(sprint.State, "active") {
			label += " (active)"
		}
		if len(option.boardNames) > 0 {
			label += " [" + strings.Join(option.boardNames, ", ") + "]"
		}
		id := strconv.Itoa(sprint.ID)
		sprintsByID[id] = sprint
		items = append(items, components.ModalItem{
			ID:     id,
			Label:  label,
			Active: sprint.ID == currentSprintID,
		})
	}

	if msg.target.createForm {
		fieldIndex := msg.target.fieldIndex
		a.onSelect = func(item components.ModalItem) tea.Cmd {
			if item.ID == "0" {
				a.createForm.SetFieldValue(fieldIndex, nil, "None")
			} else {
				sprintID, _ := strconv.Atoi(item.ID)
				a.createForm.SetFieldValue(fieldIndex, sprintID, item.Label)
			}
			return nil
		}
		a.modal.Show("Select Sprint", items)
		return a, nil
	}
	if issueKey == "" {
		return a, nil
	}

	a.onSelect = func(item components.ModalItem) tea.Cmd {
		if item.ID == "0" {
			a.optimisticFieldUpdate(issueKey, fldSprint, nil)
			return updateIssueField(a.client, issueKey, "sprint", nil)
		}
		sprint, ok := sprintsByID[item.ID]
		if !ok {
			return nil
		}
		a.optimisticFieldUpdate(issueKey, fldSprint, &sprint)
		return moveToSprint(a.client, sprint.ID, issueKey)
	}
	a.modal.Show("Sprint: "+issueKey, items)
	return a, nil
}

// handleLabelsLoaded shows the labels checklist modal
func (a *App) handleLabelsLoaded(msg labelsLoadedMsg) (tea.Model, tea.Cmd) {
	sel := a.issuesList.SelectedIssue()
	if sel == nil {
		return a, nil
	}
	cached := sel
	if c, ok := a.issueCache[sel.Key]; ok {
		cached = c
	}
	selected := make(map[string]bool)
	for _, l := range cached.Labels {
		selected[l] = true
	}
	var items []components.ModalItem
	for _, l := range msg.labels {
		items = append(items, components.ModalItem{ID: l, Label: l})
	}
	a.modal.ShowChecklist("Labels: "+sel.Key, items, selected)
	return a, nil
}

// handleComponentsLoaded shows the components checklist modal
func (a *App) handleComponentsLoaded(msg componentsLoadedMsg) (tea.Model, tea.Cmd) {
	sel := a.issuesList.SelectedIssue()
	if sel == nil {
		return a, nil
	}
	cached := sel
	if c, ok := a.issueCache[sel.Key]; ok {
		cached = c
	}
	selected := make(map[string]bool)
	for _, c := range cached.Components {
		selected[c.ID] = true
	}
	var items []components.ModalItem
	for _, c := range msg.components {
		items = append(items, components.ModalItem{ID: c.ID, Label: c.Name})
	}
	a.modal.ShowChecklist("Components: "+sel.Key, items, selected)
	return a, nil
}

// handleIssueTypesLoaded opens the create form with its default issue type,
// or shows the issue type picker modal
func (a *App) handleIssueTypesLoaded(msg issueTypesLoadedMsg) (tea.Model, tea.Cmd) {
	if a.createCtx.intent {
		a.createCtx.intent = false
		subtaskOnly := a.createCtx.subtask
		items := make([]components.ModalItem, 0, len(msg.issueTypes))
		for _, t := range msg.issueTypes {
			if t.Subtask == subtaskOnly {
				items = append(items, components.ModalItem{ID: t.ID, Label: t.Name})
			}
		}
		if len(items) == 0 {
			a.statusPanel.SetError("No issue types to create in " + a.createCtx.projectKey)
			a.createCtx = createCtx{}
			return a, nil
		}
		a.createCtx.issueTypes = items
		preferred := a.lastCreateType[a.createCtx.projectKey]
		if src := a.createCtx.duplicateFrom; src != nil && src.IssueType != nil {
			preferred = src.IssueType.ID
		}
		selected := items[0]
		for _, item := range items {
			if item.ID == preferred {
				selected = item
				break
			}
		}
		return a.handleCreateFormTypeSelected(components.CreateFormTypeSelectedMsg{TypeID: selected.ID, TypeName: selected.Label})
	}
	items := make([]components.ModalItem, 0, len(msg.issueTypes))
	for _, t := range msg.issueTypes {
		items = append(items, components.ModalItem{ID: t.ID, Label: t.Name})
	}
	a.modal.Show("Issue Type", items)
	return a, nil
}

// handleProjectsLoaded processes the project list from API
func (a *App) handleProjectsLoaded(msg projectsLoadedMsg) (tea.Model, tea.Cmd) {
	projects := msg.projects
	if !a.demoMode {
		if creds, err := config.LoadCredentials(); err == nil && creds != nil && creds.LastProject != "" {
			for i, p := range projects {
				if p.Key == creds.LastProject {
					projects[0], projects[i] = projects[i], projects[0]
					break
				}
			}
		}
	}
	a.projectList.SetProjects(projects)
	if a.projectKey == "" && len(projects) > 0 {
		a.projectKey = projects[0].Key
		a.projectID = projects[0].ID
		a.statusPanel.SetProject(a.projectKey)
		a.projectList.SetActiveKey(a.projectKey)
		a.issuesList.SetProject(a.projectKey)
		a.issuesList.SetTabIndex(a.issuesList.FirstTabIndex())
		a.ensureActiveIssueTabVisible()
		return a, a.fetchActiveTab()
	}
	return a, nil
}

// prefetchRelated batches a single JQL search for all linked issues and subtasks not yet in cache
func (a *App) prefetchRelated(issue *jira.Issue) tea.Cmd {
	if issue == nil {
		return nil
	}
	seen := make(map[string]bool)
	var keys []string

	collect := func(key string) {
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		if _, ok := a.issueCache[key]; !ok {
			keys = append(keys, key)
		}
	}

	for _, sub := range issue.Subtasks {
		collect(sub.Key)
	}
	for _, link := range issue.IssueLinks {
		if link.OutwardIssue != nil {
			collect(link.OutwardIssue.Key)
		}
		if link.InwardIssue != nil {
			collect(link.InwardIssue.Key)
		}
	}
	if issue.Parent != nil {
		collect(issue.Parent.Key)
	}
	if len(keys) == 0 {
		return nil
	}
	return batchPrefetch(a.client, keys)
}

// prefetchChildrenDetails warms issueCache for the given children so that
// drilling into one from the Sub tab doesn't require a per-key fetch. Skips
// keys that are already cached.
func (a *App) prefetchChildrenDetails(children []jira.Issue) tea.Cmd {
	var keys []string
	for _, c := range children {
		if c.Key == "" {
			continue
		}
		if _, ok := a.issueCache[c.Key]; ok {
			continue
		}
		keys = append(keys, c.Key)
	}
	if len(keys) == 0 {
		return nil
	}
	return batchPrefetch(a.client, keys)
}

// handleBatchPrefetched caches all issues from a batch prefetch
func (a *App) handleBatchPrefetched(msg batchPrefetchedMsg) (tea.Model, tea.Cmd) {
	for i := range msg.issues {
		a.issueCache[msg.issues[i].Key] = &msg.issues[i]
	}
	return a, nil
}

// handleCreateFormTypeSelected fetches create metadata for selected type
func (a *App) handleCreateFormTypeSelected(msg components.CreateFormTypeSelectedMsg) (tea.Model, tea.Cmd) {
	a.createCtx.loadingTypeID = msg.TypeID
	a.createCtx.loadingTypeName = msg.TypeName
	cacheKey := a.createCtx.projectKey + ":" + msg.TypeID
	if cached, ok := a.createMetaCache.get(cacheKey); ok {
		return a.handleCreateMetaLoaded(createMetaLoadedMsg{fields: cached, projectKey: a.createCtx.projectKey, issueTypeID: msg.TypeID, cacheVersion: a.referenceCacheVersion, fromCache: true})
	}
	a.createForm.SetLoading(true)
	*a.logFlag = true
	return a, fetchCreateMeta(a.client, a.createCtx.projectKey, msg.TypeID, a.referenceCacheVersion)
}

// handleCreatePreFormError aborts a create flow that failed before the form was
// populated. The form is hidden (never resumed empty) and the failure is shown
// as a readable status message carrying Jira's own wording.
// A failed type change keeps the open form on its previous type.
func (a *App) handleCreatePreFormError(msg createPreFormErrorMsg) (tea.Model, tea.Cmd) {
	if msg.issueTypeID != a.createCtx.loadingTypeID {
		return a, nil
	}
	text := formatCreateError(msg.err, a.createCtx.projectKey, a.createCtx.subtask)
	if key := a.createCtx.editKey; key != "" {
		text = "Cannot edit " + key + ": " + msg.err.Error()
	}
	if a.createFormPopulated() {
		a.createCtx.loadingTypeID, a.createCtx.loadingTypeName = "", ""
		a.createForm.SetError(text)
		return a, nil
	}
	a.createForm.Hide()
	a.createCtx = createCtx{}
	a.statusPanel.SetError(text)
	a.modal.ShowError("Error", []components.ModalItem{{Label: text}})
	return a, nil
}

// createFormPopulated reports whether the create form shows fields, so a
// createmeta response changes its type instead of opening it.
func (a *App) createFormPopulated() bool {
	return a.createForm.IsVisible() && a.createForm.FieldAt(0) != nil
}

// createTypeField is the Type row of the form. The subtask flow keeps its
// type, and changing an existing issue's type is a Jira move, so the row
// offers no choices there.
func (a *App) createTypeField() components.CreateFormField {
	f := components.CreateFormField{
		FieldID:      fldIssueType,
		Name:         "Type",
		Type:         components.CFFieldSingleSelect,
		DisplayValue: a.createCtx.issueTypeName,
	}
	if !a.createCtx.subtask && a.createCtx.editKey == "" {
		f.AllowedValues = a.createCtx.issueTypes
	}
	return f
}

// handleCreateMetaLoaded builds form fields from metadata
func (a *App) handleCreateMetaLoaded(msg createMetaLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.issueTypeID != a.createCtx.loadingTypeID {
		return a, nil
	}
	if msg.issueTypeID != "" {
		a.createCtx.issueTypeID = msg.issueTypeID
		a.createCtx.issueTypeName = a.createCtx.loadingTypeName
		a.createCtx.loadingTypeID, a.createCtx.loadingTypeName = "", ""
	}
	projectKey := msg.projectKey
	if projectKey == "" {
		projectKey = a.createCtx.projectKey
	}
	issueTypeID := msg.issueTypeID
	if issueTypeID == "" {
		issueTypeID = a.createCtx.issueTypeID
	}
	if projectKey != "" && issueTypeID != "" && msg.cacheVersion == a.referenceCacheVersion && !msg.fromCache {
		a.createMetaCache.set(projectKey+":"+issueTypeID, msg.fields)
	}
	fields := []components.CreateFormField{a.createTypeField()}
	if a.createCtx.parentKey != "" {
		fields = append(fields, components.CreateFormField{
			FieldID:      fldParent,
			Name:         "Parent",
			Type:         components.CFFieldSingleSelect,
			DisplayValue: a.createCtx.parentLabel,
		})
	}
	fields = append(fields, a.buildCreateFields(msg.fields)...)

	if a.createFormPopulated() {
		a.createForm.ChangeType(fields, a.createCtx.issueTypeName)
		return a, nil
	}

	title := "Create issue in " + a.createCtx.projectKey
	switch {
	case a.createCtx.editFrom != nil:
		title = "Edit " + a.createCtx.editKey
		applyEditPrefill(fields, a.createCtx.editFrom, a.isCloud)
		// Saving the plain-text fallback would flatten the rich description.
		if err := a.prefillDescriptionMarkdown(fields); err != nil {
			return a.handleEditIssueLoaded(editIssueLoadedMsg{key: a.createCtx.editKey, err: err})
		}
	case a.cfg.GUI.ShouldPrefillFromTab():
		tab := a.issuesList.ActiveTab()
		if tab.JQL != "" {
			jql := resolveTabJQL(tab, a.projectKey, a.cfg.Jira.Email)
			prefill := ParseJQLPrefill(jql)
			ApplyPrefill(fields, prefill, a.currentUser, a.isCloud)
		}
	}

	if src := a.createCtx.duplicateFrom; src != nil {
		applyDuplicatePrefill(fields, src, a.isCloud)
		_ = a.prefillDescriptionMarkdown(fields)
	}

	a.invalidateSprintFetch()
	a.createForm.SetTitle(title)
	a.createForm.ShowForm(fields, a.createCtx.issueTypeName, a.createCtx.projectKey)
	if a.createCtx.editFrom != nil {
		a.createCtx.editInitial = a.createForm.Values()
	}

	var cmds []tea.Cmd
	if _, ok := a.usersCache.get(a.projectKey); !ok {
		cmds = append(cmds, fetchUsers(a.client, a.projectKey, "", a.referenceCacheVersion))
	}
	if len(cmds) > 0 {
		return a, tea.Batch(cmds...)
	}
	return a, nil
}

// prefillDescriptionMarkdown turns an ADF description prefill into the
// Markdown the form edits, keeping the converter state for submit. On a
// conversion error the prefill keeps its plain text and the error is returned.
func (a *App) prefillDescriptionMarkdown(fields []components.CreateFormField) error {
	for i := range fields {
		if fields[i].FieldID != fldDescription || fields[i].Value == nil {
			continue
		}
		if _, isStr := fields[i].Value.(string); isStr {
			return nil
		}
		md, state, err := a.converter.ToMarkdown(fields[i].Value)
		if err != nil {
			a.statusPanel.SetError("convert description: " + err.Error())
			return err
		}
		fields[i].Value = md
		fields[i].DisplayValue = md
		a.createCtx.descConvState = state
		return nil
	}
	return nil
}

// applyDuplicatePrefill copies field values from a source issue to form fields
func applyDuplicatePrefill(fields []components.CreateFormField, src *jira.Issue, isCloud bool) {
	for i := range fields {
		switch fields[i].FieldID {
		case "summary":
			fields[i].DisplayValue = "Copy of " + src.Summary
			fields[i].Value = "Copy of " + src.Summary
		case "description":
			fields[i].DisplayValue = src.Description
			if src.DescriptionADF != nil {
				fields[i].Value = stripADFMedia(src.DescriptionADF)
			} else {
				fields[i].Value = src.Description
			}
		case fldPriority:
			if src.Priority != nil {
				fields[i].DisplayValue = src.Priority.Name
				fields[i].Value = map[string]string{"id": src.Priority.ID}
			}
		case fldAssignee:
			if src.Assignee != nil {
				fields[i].DisplayValue = src.Assignee.DisplayName
				key := fldName
				if isCloud {
					key = fldAccountID
				}
				fields[i].Value = map[string]string{key: src.Assignee.AccountID}
			}
		case fldLabels:
			if len(src.Labels) > 0 {
				fields[i].DisplayValue = strings.Join(src.Labels, ", ")
				fields[i].Value = src.Labels
			}
		case fldComponents:
			if len(src.Components) > 0 {
				comps := make([]map[string]string, 0, len(src.Components))
				names := make([]string, 0, len(src.Components))
				for _, c := range src.Components {
					comps = append(comps, map[string]string{"id": c.ID})
					names = append(names, c.Name)
				}
				fields[i].DisplayValue = strings.Join(names, ", ")
				fields[i].Value = comps
			}
		case fldSprint:
			if src.Sprint != nil {
				fields[i].DisplayValue = src.Sprint.Name
				fields[i].Value = map[string]string{"id": strconv.Itoa(src.Sprint.ID)}
			}
		default:
			if strings.HasPrefix(fields[i].FieldID, "customfield_") {
				if val, ok := src.CustomFields[fields[i].FieldID]; ok {
					display := formatCustomVal(val)
					if display == "" {
						continue
					}
					fields[i].Value = val
					fields[i].DisplayValue = display
				}
			}
		}
	}
}

// stripADFMedia removes media nodes from ADF that reference source issue attachments
func stripADFMedia(adf any) any {
	doc, ok := adf.(map[string]any)
	if !ok {
		return adf
	}
	content, ok := doc["content"].([]any)
	if !ok {
		return adf
	}
	var filtered []any
	for _, node := range content {
		n, ok := node.(map[string]any)
		if !ok {
			filtered = append(filtered, node)
			continue
		}
		nodeType, _ := n["type"].(string)
		if nodeType == "mediaSingle" || nodeType == "mediaGroup" || nodeType == "media" {
			continue
		}
		filtered = append(filtered, node)
	}
	result := make(map[string]any, len(doc))
	maps.Copy(result, doc)
	result["content"] = filtered
	return result
}

// formatCustomVal converts a custom field value to display string
func formatCustomVal(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return fmt.Sprintf("%g", val)
	case map[string]any:
		if name, ok := val["displayName"].(string); ok {
			return name
		}
		if name, ok := val["value"].(string); ok {
			return name
		}
		if name, ok := val["name"].(string); ok {
			return name
		}
		return ""
	case []any:
		var parts []string
		for _, item := range val {
			parts = append(parts, formatCustomVal(item))
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

var skipCreateFields = map[string]bool{
	"project":    true,
	"issuetype":  true,
	"attachment": true,
	"issuelinks": true,
	"parent":     true,
}

var supportedSchemaTypes = map[string]bool{
	"string":       true,
	"array":        true,
	"priority":     true,
	schemaUser:     true,
	"option":       true,
	"number":       true,
	"date":         true,
	"datetime":     true,
	"timetracking": true,
}

func (a *App) buildCreateFields(meta []jira.CreateMetaField) []components.CreateFormField {
	knownOrder := []string{"summary", "description", fldPriority, fldAssignee, fldLabels, fldComponents, fldSprint}
	metaMap := make(map[string]jira.CreateMetaField)
	for _, f := range meta {
		metaMap[f.FieldID] = f
	}

	added := make(map[string]bool)
	var fields []components.CreateFormField

	for _, fid := range knownOrder {
		mf, ok := metaMap[fid]
		if !ok {
			switch fid {
			case "summary":
				mf = jira.CreateMetaField{FieldID: "summary", Name: "Summary", Required: true, Schema: jira.CreateMetaSchema{Type: "string", System: "summary"}}
			case "description":
				mf = jira.CreateMetaField{FieldID: "description", Name: "Description", Required: false, Schema: jira.CreateMetaSchema{Type: "string", System: "description"}}
			default:
				continue
			}
		}
		fields = append(fields, a.metaToFormField(mf))
		added[fid] = true
	}

	cfgNames := make(map[string]string)
	for _, cf := range a.cfg.Fields {
		cfgNames[cf.ID] = cf.Name
	}

	var remaining []jira.CreateMetaField
	for _, mf := range meta {
		if added[mf.FieldID] || skipCreateFields[mf.FieldID] {
			continue
		}
		if !supportedSchemaTypes[mf.Schema.Type] {
			continue
		}
		remaining = append(remaining, mf)
	}
	sort.SliceStable(remaining, func(i, j int) bool {
		if remaining[i].Required != remaining[j].Required {
			return remaining[i].Required
		}
		return false
	})
	for _, mf := range remaining {
		ff := a.metaToFormField(mf)
		if name, ok := cfgNames[mf.FieldID]; ok {
			ff.Name = name
		}
		fields = append(fields, ff)
	}

	return fields
}

const (
	schemaArray = "array"
	schemaUser  = "user"
)

// metaToFormField converts one CreateMetaField to CreateFormField
func (a *App) metaToFormField(mf jira.CreateMetaField) components.CreateFormField {
	ft := components.CFFieldSingleText
	switch {
	case mf.Schema.System == "description":
		ft = components.CFFieldMultiText
	case mf.Schema.System == fldPriority || mf.Schema.System == "issuetype" || mf.Schema.System == fldSprint:
		ft = components.CFFieldSingleSelect
	case mf.Schema.System == fldAssignee || mf.Schema.System == "reporter":
		ft = components.CFFieldPerson
	case mf.Schema.System == fldLabels:
		ft = components.CFFieldMultiSelect
	case mf.Schema.System == fldComponents:
		ft = components.CFFieldMultiSelect
	case mf.Schema.Type == "option":
		ft = components.CFFieldSingleSelect
	case mf.Schema.Type == schemaArray && mf.Schema.Items == "option":
		ft = components.CFFieldMultiSelect
	case mf.Schema.Type == schemaArray && mf.Schema.Items == schemaUser:
		ft = components.CFFieldMultiSelect
	case mf.Schema.Type == schemaArray && mf.Schema.Items == "string":
		ft = components.CFFieldMultiSelect
	case mf.Schema.Type == schemaArray:
		ft = components.CFFieldMultiSelect
	case mf.Schema.Type == schemaUser:
		ft = components.CFFieldPerson
	case len(mf.AllowedValues) > 0:
		ft = components.CFFieldSingleSelect
	}

	allowed := make([]components.ModalItem, 0, len(mf.AllowedValues))
	for _, v := range mf.AllowedValues {
		allowed = append(allowed, components.ModalItem{ID: v.ID, Label: v.Name})
	}

	ff := components.CreateFormField{
		Name:          mf.Name,
		FieldID:       mf.FieldID,
		Type:          ft,
		Required:      mf.Required,
		AllowedValues: allowed,
		SchemaItems:   mf.Schema.Items,
	}

	// Default the reporter to the current user, matching Jira's own behaviour
	// (reporter = creator). The user can still change or clear it.
	if mf.Schema.System == "reporter" && a.currentUser != nil {
		key := fldName
		if a.isCloud {
			key = fldAccountID
		}
		ff.Value = map[string]string{key: a.currentUser.AccountID}
		ff.DisplayValue = a.currentUser.DisplayName
	}

	if !mf.Required && ff.DisplayValue == "" && ft != components.CFFieldMultiText {
		ff.DisplayValue = "None"
	}

	return ff
}

// handleIssueCreated closes form and refreshes issue list
func (a *App) handleIssueCreated(msg issueCreatedMsg) (tea.Model, tea.Cmd) {
	attachments := a.createCtx.attachments
	a.createForm.Hide()
	a.createCtx = createCtx{}
	if msg.issue != nil {
		a.helpBar.SetStatusMsg("Created " + msg.issue.Key)
		if a.cfg.GUI.ShouldSelectCreatedIssue() {
			a.gitDetectedKey = msg.issue.Key
			a.detailView.SetIssue(nil)
		}
		if len(attachments) > 0 {
			// Refreshing waits for the uploads: a finished refresh turns off
			// request logging and clears the status error.
			return a, uploadAttachments(a.client, msg.issue.Key, "Created", attachments)
		}
		return a, tea.Batch(a.fetchActiveTab(), fetchIssueDetail(a.client, msg.issue.Key))
	}
	components.RemoveTempAttachments(attachments)
	return a, a.fetchActiveTab()
}

// handleIssueUpdated re-fetches issue data after an update. Parent changes also
// drop the hierarchy tab cache so the next switch shows the new parent/children.
func (a *App) handleIssueUpdated(msg issueUpdatedMsg) (tea.Model, tea.Cmd) {
	if msg.field == "parent" {
		a.issuesList.InvalidateTabCache()
	}
	return a, fetchIssueDetail(a.client, msg.issueKey)
}
