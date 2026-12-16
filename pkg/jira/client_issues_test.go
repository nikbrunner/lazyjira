package jira

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nikbrunner/lazyjira/pkg/internal/testkit"
)

const singleIssueSearchJSON = `{
	"issues": [{"id": "1", "key": "PLAT-1", "fields": {"summary": "First"}}],
	"total": 1,
	"maxResults": 50,
	"startAt": 0
}`

func TestClient_SearchIssues_CloudRequestAndParse(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusOK, Body: singleIssueSearchJSON})

	result, err := client.SearchIssues(t.Context(), "project = PLAT", 0, 50)
	if err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}

	testkit.AssertEqual(t, "path", recorded.Path, "/rest/api/3/search/jql")
	testkit.AssertEqual(t, "jql query", recorded.Query.Get("jql"), "project = PLAT")
	testkit.AssertEqual(t, "startAt query", recorded.Query.Get("startAt"), "0")
	testkit.AssertEqual(t, "maxResults query", recorded.Query.Get("maxResults"), "50")

	fields := recorded.Query.Get("fields")
	for _, want := range []string{"summary", "status", "assignee", "issuetype"} {
		if !strings.Contains(fields, want) {
			t.Errorf("fields query %q missing %q", fields, want)
		}
	}

	testkit.AssertEqual(t, "Total", result.Total, 1)
	if len(result.Issues) != 1 {
		t.Fatalf("len(Issues) = %d, want 1", len(result.Issues))
	}
	testkit.AssertEqual(t, "Issues[0].Key", result.Issues[0].Key, "PLAT-1")
}

func TestClient_SearchIssues_ServerUsesV2Path(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, serverOpts(), testkit.StubResponse{Status: http.StatusOK, Body: singleIssueSearchJSON})

	if _, err := client.SearchIssues(t.Context(), "project = OPS", 0, 25); err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}

	testkit.AssertEqual(t, "path", recorded.Path, "/rest/api/2/search")
}

func TestClient_SearchIssues_CustomFieldsAppended(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusOK, Body: singleIssueSearchJSON})
	client.SetCustomFields([]string{"customfield_10015"})

	if _, err := client.SearchIssues(t.Context(), "project = PLAT", 0, 50); err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}

	if fields := recorded.Query.Get("fields"); !strings.Contains(fields, "customfield_10015") {
		t.Errorf("fields query %q missing custom field", fields)
	}
}

func TestClient_SearchIssues_HasMore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		opts ClientOpts
		body string
		want bool
	}{
		{"cloud next page token", cloudOpts(), `{"issues": [], "nextPageToken": "abc"}`, true},
		{"cloud not last", cloudOpts(), `{"issues": [], "isLast": false}`, true},
		{"cloud last page", cloudOpts(), `{"issues": [], "isLast": true}`, false},
		{"server partial page", serverOpts(), `{"issues": [{"id": "1", "key": "OPS-1", "fields": {}}], "total": 3, "startAt": 0}`, true},
		{"server complete", serverOpts(), singleIssueSearchJSON, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, _ := newRecordingClient(t, tc.opts, testkit.StubResponse{Status: http.StatusOK, Body: tc.body})
			result, err := client.SearchIssues(t.Context(), "project = X", 0, 1)
			if err != nil {
				t.Fatalf("SearchIssues: %v", err)
			}
			testkit.AssertEqual(t, "HasMore", result.HasMore, tc.want)
		})
	}
}

func TestClient_SearchIssues_PagesUntilMaxResults(t *testing.T) {
	t.Parallel()

	issue := func(key string) string { return `{"id": "` + key + `", "key": "` + key + `", "fields": {}}` }
	cases := []struct {
		name       string
		opts       ClientOpts
		pages      []string
		wantKeys   int
		wantMore   bool
		checkQuery func(t *testing.T, second testkit.RecordedRequest)
	}{
		{
			name: "cloud follows the page token",
			opts: cloudOpts(),
			pages: []string{
				`{"issues": [` + issue("A-1") + `, ` + issue("A-2") + `], "nextPageToken": "tok"}`,
				`{"issues": [` + issue("A-3") + `], "nextPageToken": "tok2"}`,
			},
			wantKeys: 3,
			wantMore: true,
			checkQuery: func(t *testing.T, second testkit.RecordedRequest) {
				t.Helper()
				testkit.AssertEqual(t, "second nextPageToken", second.Query.Get("nextPageToken"), "tok")
				testkit.AssertEqual(t, "second maxResults", second.Query.Get("maxResults"), "1")
			},
		},
		{
			name: "server advances startAt",
			opts: serverOpts(),
			pages: []string{
				`{"issues": [` + issue("A-1") + `, ` + issue("A-2") + `], "total": 3, "startAt": 0}`,
				`{"issues": [` + issue("A-3") + `], "total": 3, "startAt": 2}`,
			},
			wantKeys: 3,
			wantMore: false,
			checkQuery: func(t *testing.T, second testkit.RecordedRequest) {
				t.Helper()
				testkit.AssertEqual(t, "second startAt", second.Query.Get("startAt"), "2")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			responses := make([]testkit.StubResponse, len(tc.pages))
			for i, body := range tc.pages {
				responses[i] = testkit.StubResponse{Status: http.StatusOK, Body: body}
			}
			client, recorded := newSequenceClient(t, tc.opts, responses...)
			result, err := client.SearchIssues(t.Context(), "project = A", 0, 3)
			if err != nil {
				t.Fatalf("SearchIssues: %v", err)
			}
			testkit.AssertEqual(t, "requests", len(*recorded), 2)
			testkit.AssertEqual(t, "issues", len(result.Issues), tc.wantKeys)
			testkit.AssertEqual(t, "HasMore", result.HasMore, tc.wantMore)
			tc.checkQuery(t, (*recorded)[1])
		})
	}
}

func TestClient_GetMyIssues_FiresCurrentUserJQL(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusOK, Body: singleIssueSearchJSON})

	if _, err := client.GetMyIssues(t.Context()); err != nil {
		t.Fatalf("GetMyIssues: %v", err)
	}

	if jql := recorded.Query.Get("jql"); !strings.Contains(jql, "assignee=currentUser()") {
		t.Errorf("jql %q missing assignee=currentUser()", jql)
	}
}

func TestClient_GetTransitions_ParsesList(t *testing.T) {
	t.Parallel()

	const transitionsJSON = `{"transitions": [
		{"id": "11", "name": "To Do", "to": {"id": "1", "name": "Open"}},
		{"id": "21", "name": "Done", "to": {"id": "5", "name": "Closed"}}
	]}`

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusOK, Body: transitionsJSON})

	transitions, err := client.GetTransitions(t.Context(), "PLAT-1")
	if err != nil {
		t.Fatalf("GetTransitions: %v", err)
	}

	testkit.AssertEqual(t, "path", recorded.Path, "/rest/api/3/issue/PLAT-1/transitions")
	if len(transitions) != 2 {
		t.Fatalf("len(transitions) = %d, want 2", len(transitions))
	}
	testkit.AssertEqual(t, "transitions[0].Name", transitions[0].Name, "To Do")
	if transitions[0].To == nil {
		t.Fatal("transitions[0].To is nil")
	}
	testkit.AssertEqual(t, "transitions[0].To.Name", transitions[0].To.Name, "Open")
}

func TestClient_DoTransition_PostsTransitionID(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusNoContent})

	if err := client.DoTransition(t.Context(), "PLAT-1", "21", ""); err != nil {
		t.Fatalf("DoTransition: %v", err)
	}

	testkit.AssertEqual(t, "method", recorded.Method, http.MethodPost)
	testkit.AssertEqual(t, "path", recorded.Path, "/rest/api/3/issue/PLAT-1/transitions")

	body := decodeBody(t, recorded.Body)
	transition, _ := body["transition"].(map[string]any)
	if transition["id"] != "21" {
		t.Errorf("body transition.id = %v, want 21", transition["id"])
	}
}

func TestClient_GetTransitions_ParsesResolutionOptions(t *testing.T) {
	t.Parallel()

	const transitionsJSON = `{"transitions": [
		{"id": "31", "name": "Mark Done", "to": {"id": "5", "name": "Done", "statusCategory": {"key": "done"}},
		 "fields": {"resolution": {"required": true, "allowedValues": [
			{"id": "1", "name": "Fixed"},
			{"id": "2", "value": "Won't Do"}
		]}}},
		{"id": "11", "name": "Start Progress", "to": {"id": "3", "name": "In Progress", "statusCategory": {"key": "indeterminate"}}}
	]}`

	client, _ := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusOK, Body: transitionsJSON})

	transitions, err := client.GetTransitions(t.Context(), "PLAT-1")
	if err != nil {
		t.Fatalf("GetTransitions: %v", err)
	}
	if len(transitions) != 2 {
		t.Fatalf("len(transitions) = %d, want 2", len(transitions))
	}

	done := transitions[0]
	if !done.ResolutionRequired {
		t.Error("done transition should require a resolution")
	}
	want := []Resolution{{ID: "1", Name: "Fixed"}, {ID: "2", Name: "Won't Do"}}
	for i, r := range want {
		testkit.AssertEqual(t, "resolution", done.Resolutions[i], r)
	}
	testkit.AssertEqual(t, "To.CategoryKey", done.To.CategoryKey, "done")

	if len(transitions[1].Resolutions) != 0 {
		t.Errorf("start transition resolutions = %+v, want none", transitions[1].Resolutions)
	}
}

func TestClient_DoTransition_SendsResolutionID(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusNoContent})

	if err := client.DoTransition(t.Context(), "PLAT-1", "31", "10002"); err != nil {
		t.Fatalf("DoTransition: %v", err)
	}

	fields, _ := decodeBody(t, recorded.Body)["fields"].(map[string]any)
	resolution, _ := fields["resolution"].(map[string]any)
	testkit.AssertEqual(t, "body fields.resolution.id", resolution["id"], "10002")
}

func TestClient_DoTransition_OmitsFieldsWithoutResolution(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{Status: http.StatusNoContent})

	if err := client.DoTransition(t.Context(), "PLAT-1", "11", ""); err != nil {
		t.Fatalf("DoTransition: %v", err)
	}

	if _, ok := decodeBody(t, recorded.Body)["fields"]; ok {
		t.Error("body carries fields although no resolution was picked")
	}
}

func TestClient_CreateIssue_SendsSprintAsResolvedField(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{
		Status: http.StatusCreated,
		Body:   `{"id": "10010", "key": "PLAT-99"}`,
	})
	client.sprintFieldID = "customfield_10020"

	if _, err := client.CreateIssue(t.Context(), map[string]any{"summary": "New bug", "sprint": 42}); err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}

	fields, _ := decodeBody(t, recorded.Body)["fields"].(map[string]any)
	if _, ok := fields["sprint"]; ok || fields["customfield_10020"] != float64(42) {
		t.Errorf("body fields = %#v, want sprint 42 under customfield_10020", fields)
	}
}

func TestClient_CreateIssue_WrapsFieldsAndParses(t *testing.T) {
	t.Parallel()

	client, recorded := newRecordingClient(t, cloudOpts(), testkit.StubResponse{
		Status: http.StatusCreated,
		Body:   `{"id": "10010", "key": "PLAT-99"}`,
	})

	issue, err := client.CreateIssue(t.Context(), map[string]any{"summary": "New bug"})
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}

	testkit.AssertEqual(t, "method", recorded.Method, http.MethodPost)
	testkit.AssertEqual(t, "path", recorded.Path, "/rest/api/3/issue")

	body := decodeBody(t, recorded.Body)
	fields, ok := body["fields"].(map[string]any)
	if !ok {
		t.Fatalf("expected fields wrapper, got %#v", body)
	}
	if fields["summary"] != "New bug" {
		t.Errorf("body fields.summary = %v, want New bug", fields["summary"])
	}
	testkit.AssertEqual(t, "created issue Key", issue.Key, "PLAT-99")
}
