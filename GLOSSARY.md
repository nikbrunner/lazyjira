# Ubiquitous Language

## Jira issues

| Term | Definition | Aliases to avoid |
| --- | --- | --- |
| **Issue** | A Jira work item with a unique issue key and associated fields. | Ticket, item without qualification |
| **Issue key** | The human-readable identifier of an issue, such as `WEBSDK-205`. | Issue ID, number |
| **Summary** | The short title stored in an issue's Jira summary field. | Description, body |
| **Status** | An issue's named position in its Jira workflow, such as Open or In Progress. | State without qualification |
| **Transition** | A Jira workflow move from an issue's current status to another reachable one. A transition's screen carries the fields Jira asks for, the resolution among them. | Status change |
| **Resolution** | The reason an issue is done, such as Fixed or Won't Do. `t` offers the transition's resolutions before the move. | Close reason, status |
| **Status indicator** | The displayed representation of a status, such as a symbol, abbreviation, or configured text label. | Status color, status emoji when the value is text |
| **Issue type** | The Jira classification of an issue, such as Task or Story. | Type without qualification |
| **Priority** | The Jira priority assigned to an issue. | Status, severity |
| **Assignee** | The Jira user assigned to an issue. | Owner |
| **Updated age** | The elapsed time since an issue's last update, displayed as a relative value such as `2h`. | Issue age, creation age |

## Git integration

| Term | Definition | Aliases to avoid |
| --- | --- | --- |
| **Branch format rule** | A `git.branchFormat` entry that selects a naming template by issue type. `yb` copies the branch name it produces. | Copy-only format |

## Workspace and panes

| Term | Definition | Aliases to avoid |
| --- | --- | --- |
| **Jira project** | A Jira collection of issues identified by a shared project key. | Space without qualification |
| **Project selector** | The compact workspace control showing the active Jira project. | Project picker |
| **Project picker** | The overlay listing Jira projects available for selection. | Project selector |
| **App status panel** | The display-only panel showing app version, account, authentication method, host, and connection state. | Account status panel, Info |
| **Issue info pane** | The interactive pane for an issue's fields, links, and subtasks. | Account info, Info without qualification |
| **Issue link** | A typed relation between two issues, read from each end with the link type's phrase, such as `blocks` from one issue and `is blocked by` from the other. The Issue info pane's Lnk tab lists, adds, and removes them. | Relation, dependency |
| **Issue details pane** | The interactive pane for an issue's description, comments, and history. | Issue info pane |
| **Command log** | The display-only panel along the bottom of the workspace listing the Jira requests the app made. `@` toggles it; `gui.showCommandLog` sets whether it starts visible. | Request log, log panel |
| **Key sequence** | A binding of several keys pressed one after another, such as `gg` or the `y` copy keys. The first key waits for the next, but only in a pane where the first key has completions; any key that does not complete the sequence, `esc` included, cancels it and does nothing else. | Chord, prefix without qualification |
| **Sequence hint** | The popup at the bottom right listing the keys that complete a pending key sequence in the focused pane, each with its action. | Which-key, hint bar |
| **Issue Edit View** | The full-screen view for writing an issue's type, summary, description, fields, and images. `n` opens it to create an issue, `e` to edit one, `#` to edit one by key. | Create form, create issue form, edit form |

## Issue-list layout

| Term | Definition | Aliases to avoid |
| --- | --- | --- |
| **Issues panel** | The bordered screen region containing the column header row, issue rows, and footer for the active issue tab. | Issue list when referring to the whole panel |
| **Issue tab** | A named issue collection shown in the Issue tabs pane, usually defined by a JQL query. A configured tab can be limited to certain projects. | Column, panel |
| **Issue tabs pane** | The focusable vertical pane listing issue tabs beside the Issues panel. Focusing it leaves the active issue tab unchanged. | Issues panel, issue list |
| **JQL query** | A Jira Query Language expression defining which issues Jira returns and their ordering. | Local filter |
| **Local filter** | A text filter applied to issues already loaded for the active issue tab. It matches key, summary, and assignee, and descriptions when opened with the body search key. | JQL query, search without qualification |
| **Issue lookup** | The prompt opened with `#` that completes a project key, then an issue key, and opens that issue in the Issue Edit View. | Quick open, go to issue |
| **Picker filter** | A per-tab selection of statuses, issue types, and priorities that narrows the loaded issues. Values in one group are alternatives; groups combine with each other and with the local filter. | Local filter, JQL query |
| **Status order** | The configured `statusOrder` list that groups issue lists by status while keeping JQL order within each status. | JQL ordering, sort without qualification |
| **Issue list** | The ordered collection of issues in the active issue tab after status order and any local or picker filter are applied. | Visible rows when referring to all matching issues |
| **Issue row** | The table-like line representing one issue through its configured columns. | Current line, cell |
| **Marked issue** | An issue in the issue list picked for a bulk action with `space` or a `v` range, shown with a mark before its issue row. Selection refers to the cursor row. | Selected issue |
| **Column** | An aligned vertical slot for one configured issue field, in `issueListFields` order. | Field when referring to layout |
| **Cell** | The displayed value at the intersection of an issue row and a column. | Column, row |
| **Column header row** | The fixed row of field labels above the issue rows inside the Issues panel. | Header without qualification, table-header-like row |
| **Viewport** | The portion of the issue list that fits in the panel's available row space. | Issue list when referring only to the on-screen subset |
| **Display width** | The number of terminal character cells occupied by text, accounting for wide characters and excluding ANSI escape sequences. | Byte length, character count |
| **Summary width** | The shared display width of the Summary column, fitted to the longest summary in the issue list, capped by available space, and at least as wide as its header. | Remaining width, per-row width |
| **Trailing space** | The unused horizontal area between the final column and the panel's right border. | Summary padding, column gap |

## Selection and colors

| Term | Definition | Aliases to avoid |
| --- | --- | --- |
| **Selected issue** | The issue targeted by issue-list navigation and issue actions. | Current line, highlighted cell |
| **Selection highlight** | The background marking the selected row, including its cells, inter-column spaces, and trailing space. | Column color, current-line color |
| **Column color** | The stable ANSI foreground color assigned to a field's header and values, independent of column order or issue status. | Selection color, status-dependent color |
| **ANSI palette** | The terminal-defined indexed colors used for column text. | ASCII colors |
| **Terminal background** | The terminal's default background color used as the basis for the selection highlight. | Highlight background, ANSI accent |
| **Highlight override** | An explicit `highlight` value in the theme configuration that takes precedence over the background-derived selection color. | Column color setting |

## Relationships

- The **Project selector** shows the active **Jira project** and opens the **Project picker** to select another.
- The **App status panel** shows app and connection information without taking focus.
- The **Issue info pane** provides field editing and relationship navigation; the **Issue details pane** presents issue description, comments, and history.
- The **Issue Edit View** creates an **Issue** or edits the **Selected issue**; editing from the **Issue info pane** stays one field at a time.
- The **Issue Edit View** shows the **Jira project** of the issue it writes, which for a subtask is the parent's project, beside the **App status panel**.
- The **Issue tabs pane** lists the **Issue tabs**; its active tab determines the **Issue list** shown in the **Issues panel**.
- An **Issue tab** contains zero or more **Issues**; an **Issue** can appear in more than one tab.
- A **Local filter** and a **Picker filter** narrow the active tab's loaded issues into the current **Issue list**; **Status order** sets its order.
- Each **Issue row** represents one **Issue** and contains one **Cell** per configured **Column**.
- The **Column header row** and all **Issue rows** share column order and widths.
- The **Viewport** contains a subset of the **Issue rows**; **Summary width** accounts for the full **Issue list**, including off-screen issues.
- **Trailing space** belongs to the row after its final **Column**, not to the Summary column.
- A focused **Issue list** uses a **Selection highlight** for its **Selected issue**, while retaining each **Column color**.
- The **Selection highlight** is derived from the **Terminal background** unless a **Highlight override** applies: 8% toward white on dark backgrounds, or 8% toward black on light backgrounds.

## Example dialogue

> **Dev:** "Should **Summary width** use only the **Issue rows** inside the **Viewport**?"
>
> **Domain expert:** "No. Use every **Summary** in the current **Issue list**, including off-screen issues, so columns stay aligned while scrolling."
>
> **Dev:** "If a **Local filter** removes the longest summary, can the following **Columns** move left?"
>
> **Domain expert:** "Yes. The Summary column shrinks, and the released width becomes **Trailing space** after the final column."
>
> **Dev:** "Does the **Selection highlight** replace the **Column colors**?"
>
> **Domain expert:** "No. Column colors belong to the text; the highlight covers the selected row's entire background, including gaps and trailing space."
>
> **Dev:** "If the **App status panel** cannot take focus, can I still edit fields in the **Issue info pane**?"
>
> **Domain expert:** "Yes. The **Issue info pane** stays interactive; the **Project selector** opens the **Project picker** to switch **Jira projects**."

## Flagged ambiguities

- Atlassian Cloud calls a **Jira project** a "Jira space"; this repository uses project in its API and code. A Confluence space is a different entity.
- Bare "Info" can mean account/connection information or issue metadata; use **App status panel** or **Issue info pane**.
- Bare "Status" can mean connection state in the **App status panel** or an issue's workflow **Status**; qualify it when the context is unclear.
- "Header" can mean a panel title, the issue-detail heading, or the table labels; use **Column header row** for the labels above issue rows.
- "Issue list" can mean the entire bordered panel or only the rows on screen; use **Issues panel**, **Issue list**, and **Viewport** for those distinct scopes.
- "Field" is Jira data, while **Column** is its presentation in the issue list; not every field is displayed as a column.
- "Summary" means the issue title, not its longer description; use **Summary width** when discussing the column's layout.
- "Longest displayed summary" can mean the longest summary in the viewport; calculate **Summary width** from the current **Issue list**, including off-screen issues.
- "Current line highlight" can suggest a cell-level effect; use **Selected issue** for the navigation target and **Selection highlight** for the full-row background.
- "Different column" can mean either a different foreground color or a divider; use **Column color** for text styling and "column separator" for the divider.
- "ASCII colors" means **ANSI palette** here; the background-derived **Selection highlight** is an RGB shade, approximated by the available palette on terminals without truecolor.
- "Updated" is the UI label, while **Updated age** describes the relative value beneath it; it is not the time since issue creation.
- UI labels such as `Key`, `Type`, and `Updated`, and configuration identifiers such as `issueListFields`, retain their existing spelling; use the qualified glossary terms in discussion.
