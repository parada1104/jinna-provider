package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestReadToolRegistryNamesAndAnnotations(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusOK, `{}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	got := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		got = append(got, tool.Name)
		if containsToolName(readToolNames, tool.Name) && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
			t.Errorf("tool %q annotations = %#v, want readOnlyHint", tool.Name, tool.Annotations)
		}
		if tool.InputSchema == nil {
			t.Errorf("tool %q has nil input schema", tool.Name)
		}
	}
	if !reflect.DeepEqual(got, allToolNames) {
		t.Fatalf("tool names = %v, want %v", got, allToolNames)
	}
}

func TestReadToolsRequestAndResponseParity(t *testing.T) {
	type testCase struct {
		name      string
		arguments map[string]any
		method    string
		path      string
		pageSize  string
		offset    string
		filters   string
		body      string
	}
	tests := []testCase{
		{name: "health", method: http.MethodGet, path: "/api/v3/users/me"},
		{name: "projects_list", arguments: map[string]any{"page_size": 12, "offset": 3}, method: http.MethodGet, path: "/api/v3/projects", pageSize: "12", offset: "3"},
		{name: "statuses_list", method: http.MethodGet, path: "/api/v3/statuses"},
		{name: "types_list", arguments: map[string]any{"project_id": 7}, method: http.MethodGet, path: "/api/v3/projects/7/types"},
		{name: "users_list", arguments: map[string]any{"project_id": "demo"}, method: http.MethodGet, path: "/api/v3/workspaces/demo/available_assignees"},
		{name: "queries_list", arguments: map[string]any{"project_id": "demo", "page_size": 9, "offset": 2}, method: http.MethodGet, path: "/api/v3/projects/demo/queries", pageSize: "9", offset: "2"},
		{name: "query_get", arguments: map[string]any{"query_id": 4}, method: http.MethodGet, path: "/api/v3/queries/4"},
		{name: "query_default", method: http.MethodGet, path: "/api/v3/queries/default"},
		{name: "priorities_list", method: http.MethodGet, path: "/api/v3/priorities"},
		{name: "categories_list", arguments: map[string]any{"project_id": "demo"}, method: http.MethodGet, path: "/api/v3/projects/demo/categories"},
		{name: "versions_list", arguments: map[string]any{"project_id": "demo"}, method: http.MethodGet, path: "/api/v3/projects/demo/versions"},
		{name: "work_packages_list", arguments: map[string]any{"project_id": "demo", "filters": []any{map[string]any{"status": map[string]any{"operator": "=", "values": []any{"open"}}}}, "page_size": 25, "offset": 2}, method: http.MethodGet, path: "/api/v3/projects/demo/work_packages", pageSize: "25", offset: "2"},
		{name: "work_package_get", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/work_packages/42"},
		{name: "work_package_activities", arguments: map[string]any{"work_package_id": 42, "page_size": 11, "offset": 2}, method: http.MethodGet, path: "/api/v3/work_packages/42/activities", pageSize: "11", offset: "2"},
		{name: "work_package_available_projects", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/work_packages/42/available_projects"},
		{name: "work_package_relation_candidates", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/work_packages/42/available_relation_candidates"},
		{name: "work_package_available_watchers", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/work_packages/42/available_watchers"},
		{name: "work_package_revisions", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/work_packages/42/revisions"},
		{name: "revision_get", arguments: map[string]any{"revision_id": 5}, method: http.MethodGet, path: "/api/v3/revisions/5"},
		{name: "work_package_watchers_list", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/work_packages/42/watchers"},
		{name: "work_package_relations_list", arguments: map[string]any{"work_package_id": 42}, method: http.MethodGet, path: "/api/v3/relations", filters: `[{"involved":{"operator":"=","values":["42"]}}]`},
		{name: "time_entries_list", arguments: map[string]any{"filters": []any{map[string]any{"user": map[string]any{"operator": "=", "values": []any{"me"}}}}, "page_size": 8, "offset": 4}, method: http.MethodGet, path: "/api/v3/time_entries", pageSize: "8", offset: "4"},
		{name: "time_entry_get", arguments: map[string]any{"time_entry_id": 6}, method: http.MethodGet, path: "/api/v3/time_entries/6"},
		{name: "memberships_list", arguments: map[string]any{"project_id": "demo", "page_size": 17, "offset": 3}, method: http.MethodGet, path: "/api/v3/memberships", pageSize: "17", offset: "3"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var mu sync.Mutex
			var gotRequest *http.Request
			var gotBody []byte
			client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
				mu.Lock()
				defer mu.Unlock()
				gotRequest = request.Clone(request.Context())
				if request.Body != nil {
					var err error
					gotBody, err = io.ReadAll(request.Body)
					if err != nil {
						return nil, err
					}
				}
				return jsonResponse(http.StatusOK, `{"domain":"`+test.name+`","unknownField":{"kept":true}}`), nil
			})
			session, closeSession := connectTestSession(t, client)
			defer closeSession()

			result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: test.name, Arguments: test.arguments})
			if err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
			if result.IsError {
				t.Fatalf("CallTool() returned tool error: %#v", result.Content)
			}
			output, ok := result.StructuredContent.(map[string]any)
			if !ok {
				t.Fatalf("StructuredContent type = %T, want map[string]any", result.StructuredContent)
			}
			unknown, ok := output["unknownField"].(map[string]any)
			if !ok || unknown["kept"] != true {
				t.Fatalf("StructuredContent = %#v, want unknown field preserved", output)
			}
			mu.Lock()
			request := gotRequest
			body := append([]byte(nil), gotBody...)
			mu.Unlock()
			if request == nil || request.Method != test.method || request.URL.Path != test.path {
				t.Fatalf("request = %#v, want %s %s", request, test.method, test.path)
			}
			query := request.URL.Query()
			if test.pageSize != "" && query.Get("pageSize") != test.pageSize {
				t.Errorf("pageSize = %q, want %q", query.Get("pageSize"), test.pageSize)
			}
			if test.offset != "" && query.Get("offset") != test.offset {
				t.Errorf("offset = %q, want %q", query.Get("offset"), test.offset)
			}
			if test.filters != "" && query.Get("filters") != test.filters {
				t.Errorf("filters = %q, want %q", query.Get("filters"), test.filters)
			}
			if test.body != "" && string(body) != test.body {
				t.Errorf("body = %q, want %q", body, test.body)
			}
		})
	}
}

func TestReadToolArgumentValidationAndUnknownTool(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		t.Fatal("invalid arguments made an HTTP request")
		return nil, nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	tests := []struct {
		name string
		args map[string]any
	}{
		{name: "work_package_get", args: map[string]any{"url": "https://arbitrary.invalid"}},
		{name: "work_package_get", args: map[string]any{}},
		{name: "work_packages_list", args: map[string]any{"project_id": "demo", "filters": map[string]any{"status": "open"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: test.name, Arguments: test.args}); err == nil {
				t.Fatal("CallTool() error = nil, want invalid params")
			}
		})
	}
	if _, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "arbitrary_request"}); err == nil {
		t.Fatal("CallTool(unknown) error = nil")
	}
}

func TestReadToolPaginationDefaultsAndOffsetOnly(t *testing.T) {
	var requests []*http.Request
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		requests = append(requests, request.Clone(request.Context()))
		return jsonResponse(http.StatusOK, `{}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	calls := []struct {
		name string
		args map[string]any
		want string
	}{
		{name: "projects_list", want: "offset=1&pageSize=100"},
		{name: "work_package_activities", args: map[string]any{"work_package_id": "42", "offset": 6}, want: "offset=6&pageSize=30"},
		{name: "work_packages_list", args: map[string]any{"project_id": "demo"}, want: "offset=1&pageSize=50"},
	}
	for _, call := range calls {
		if _, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: call.name, Arguments: call.args}); err != nil {
			t.Fatalf("CallTool(%s) error = %v", call.name, err)
		}
	}
	if len(requests) != len(calls) {
		t.Fatalf("request count = %d, want %d", len(requests), len(calls))
	}
	for i, request := range requests {
		if got := request.URL.RawQuery; got != calls[i].want {
			t.Errorf("request %d query = %q, want %q", i, got, calls[i].want)
		}
	}
}

func TestReadToolsServeConcurrentCalls(t *testing.T) {
	var mu sync.Mutex
	var requests int
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		mu.Lock()
		requests++
		mu.Unlock()
		return jsonResponse(http.StatusOK, `{"concurrent":true}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	calls := []struct {
		name string
		args map[string]any
	}{
		{name: "projects_list"},
		{name: "statuses_list"},
		{name: "types_list", args: map[string]any{"project_id": 7}},
		{name: "work_package_get", args: map[string]any{"work_package_id": 42}},
	}
	errCh := make(chan error, len(calls))
	var wait sync.WaitGroup
	for _, call := range calls {
		call := call
		wait.Add(1)
		go func() {
			defer wait.Done()
			result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: call.name, Arguments: call.args})
			if err != nil {
				errCh <- err
				return
			}
			if result.IsError {
				errCh <- errors.New("concurrent read call returned tool error")
			}
		}()
	}
	wait.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent CallTool() error = %v", err)
	}
	mu.Lock()
	gotRequests := requests
	mu.Unlock()
	if gotRequests != len(calls) {
		t.Fatalf("concurrent request count = %d, want %d", gotRequests, len(calls))
	}
}

func TestReadToolErrorsDoNotLeakToken(t *testing.T) {
	const token = "read-secret-token"
	client := newTestClientWithToken(t, token, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusUnauthorized, `{"message":"invalid read-secret-token","errorIdentifier":"read-read-secret-token"}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "projects_list"})
	if err != nil {
		t.Fatalf("CallTool() error = %v, want tool error result", err)
	}
	if !result.IsError {
		t.Fatal("CallTool() IsError = false, want true")
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), token) {
		t.Fatalf("tool error contains token %q: %s", token, encoded)
	}
}

var allToolNames = []string{
	"categories_list",
	"custom_field_get",
	"custom_field_item_get",
	"custom_field_items_list",
	"custom_option_get",
	"health",
	"label_get",
	"labels_list",
	"memberships_list",
	"portfolio_get",
	"portfolios_list",
	"priorities_list",
	"program_get",
	"programs_list",
	"projects_list",
	"queries_list",
	"query_default",
	"query_get",
	"revision_get",
	"statuses_list",
	"time_entries_list",
	"time_entry_activity_get",
	"time_entry_create",
	"time_entry_delete",
	"time_entry_form_create",
	"time_entry_form_update",
	"time_entry_get",
	"time_entry_schema_get",
	"time_entry_update",
	"types_list",
	"users_list",
	"versions_list",
	"work_package_activities",
	"work_package_available_projects",
	"work_package_available_watchers",
	"work_package_comment_create",
	"work_package_create",
	"work_package_form_create",
	"work_package_form_update",
	"work_package_get",
	"work_package_relation_candidates",
	"work_package_relation_get",
	"work_package_relations_add",
	"work_package_relations_list",
	"work_package_relations_remove",
	"work_package_relations_update",
	"work_package_revisions",
	"work_package_update",
	"work_package_watchers_add",
	"work_package_watchers_list",
	"work_package_watchers_remove",
	"work_packages_list",
}

func containsToolName(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}

var readToolNames = []string{
	"categories_list",
	"custom_field_get",
	"custom_field_item_get",
	"custom_field_items_list",
	"custom_option_get",
	"health",
	"label_get",
	"labels_list",
	"memberships_list",
	"portfolio_get",
	"portfolios_list",
	"priorities_list",
	"program_get",
	"programs_list",
	"projects_list",
	"queries_list",
	"query_default",
	"query_get",
	"revision_get",
	"statuses_list",
	"time_entries_list",
	"time_entry_activity_get",
	"time_entry_get",
	"time_entry_schema_get",
	"types_list",
	"users_list",
	"versions_list",
	"work_package_activities",
	"work_package_available_projects",
	"work_package_available_watchers",
	"work_package_get",
	"work_package_relation_candidates",
	"work_package_relation_get",
	"work_package_relations_list",
	"work_package_revisions",
	"work_package_watchers_list",
	"work_packages_list",
}
