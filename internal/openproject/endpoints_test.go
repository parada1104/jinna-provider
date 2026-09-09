package openproject

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/parada1104/jinna-provider/internal/config"
)

func endpointResponse(status int, body string, request *http.Request) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func TestLookupEndpointsPreserveRawResponsesAndRequestShapes(t *testing.T) {
	ctx := context.Background()
	var requests []*http.Request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		switch r.URL.Path {
		case "/api/v3/users/me":
			return endpointResponse(http.StatusOK, `{"id":1,"custom":"kept"}`, r), nil
		case "/api/v3/projects":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","total":1,"_embedded":{"elements":[{"id":7,"extra":true}]}}`, r), nil
		case "/api/v3/statuses":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":3,"name":"Open"}]}}`, r), nil
		case "/api/v3/projects/demo/types":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":2,"customType":true}]}}`, r), nil
		case "/api/v3/projects/demo/available_assignees":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":11,"customUser":"kept"}]}}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected path"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	me, err := client.GetMe(ctx)
	if err != nil || me["custom"] != "kept" {
		t.Fatalf("GetMe() = %#v, %v; want unknown field preserved", me, err)
	}
	projects, err := client.ListProjects(ctx)
	if err != nil || projects["_embedded"].(map[string]any)["elements"] == nil {
		t.Fatalf("ListProjects() = %#v, %v", projects, err)
	}
	if _, err = client.ListStatuses(ctx); err != nil {
		t.Fatalf("ListStatuses() error = %v", err)
	}
	if _, err = client.ListTypesForProject(ctx, "demo"); err != nil {
		t.Fatalf("ListTypesForProject() error = %v", err)
	}
	assignees, err := client.ListAvailableAssigneesForProject(ctx, "demo")
	if err != nil || assignees["_embedded"].(map[string]any)["elements"] == nil {
		t.Fatalf("ListAvailableAssigneesForProject() = %#v, %v", assignees, err)
	}

	if len(requests) != 5 {
		t.Fatalf("requests = %d, want 5", len(requests))
	}
	wantPaths := []string{
		"/api/v3/users/me",
		"/api/v3/projects",
		"/api/v3/statuses",
		"/api/v3/projects/demo/types",
		"/api/v3/projects/demo/available_assignees",
	}
	for i, request := range requests {
		if request.Method != http.MethodGet || request.URL.Path != wantPaths[i] {
			t.Errorf("request %d = %s %s, want GET %s", i, request.Method, request.URL.Path, wantPaths[i])
		}
		if request.Body != nil {
			body, readErr := io.ReadAll(request.Body)
			if readErr != nil || len(body) != 0 {
				t.Errorf("request %d body = %q, %v; want empty", i, body, readErr)
			}
		}
	}
	if got := requests[1].URL.Query(); got.Get("pageSize") != "100" || got.Get("offset") != "1" || requests[1].URL.RawQuery != "offset=1&pageSize=100" {
		t.Fatalf("ListProjects() query = %q (%v), want exact offset=1&pageSize=100", requests[1].URL.RawQuery, got)
	}
}

func TestListAvailableAssigneesWorkspace404FallsBackExactlyOnce(t *testing.T) {
	var paths []string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/api/v3/workspaces/1/available_assignees":
			return endpointResponse(http.StatusNotFound, `{"message":"workspace route unavailable"}`, r), nil
		case "/api/v3/projects/1/available_assignees":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":1}]}}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	got, err := client.ListAvailableAssignees(context.Background(), 1)
	if err != nil || got["_embedded"] == nil {
		t.Fatalf("ListAvailableAssignees() = %#v, %v", got, err)
	}
	want := []string{"/api/v3/workspaces/1/available_assignees", "/api/v3/projects/1/available_assignees"}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want exactly %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("path %d = %q, want %q", i, paths[i], want[i])
		}
	}
}

func TestListAvailableAssigneesDoesNotFallbackForNon404(t *testing.T) {
	var calls int
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return endpointResponse(http.StatusForbidden, `{"message":"denied","errorIdentifier":"urn:denied"}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	_, err = client.ListAvailableAssignees(context.Background(), "demo")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden {
		t.Fatalf("ListAvailableAssignees() error = %v (%T), want HTTP 403 APIError", err, err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestListWorkPackagesFiltersAndPagination(t *testing.T) {
	var requests []*http.Request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		if r.URL.Path != "/api/v3/projects/demo/work_packages" {
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected path"}`, r), nil
		}
		return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":7,"lockVersion":4,"custom":"preserved"}]},"unknownTopLevel":true}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	ctx := context.Background()
	defaultResult, err := client.ListWorkPackages(ctx, "demo", nil)
	if err != nil || defaultResult["unknownTopLevel"] != true {
		t.Fatalf("ListWorkPackages(default) = %#v, %v; want unknown fields preserved", defaultResult, err)
	}
	filters := []map[string]any{{
		"status": map[string]any{
			"operator": "=",
			"values":   []string{"open"},
		},
	}}
	result, err := client.ListWorkPackages(ctx, "demo", filters, 25, 2)
	if err != nil || result["unknownTopLevel"] != true {
		t.Fatalf("ListWorkPackages(explicit) = %#v, %v", result, err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if requests[0].Method != http.MethodGet || requests[0].URL.Path != "/api/v3/projects/demo/work_packages" {
		t.Errorf("default request = %s %s, want GET /api/v3/projects/demo/work_packages", requests[0].Method, requests[0].URL.Path)
	}
	if requests[0].URL.RawQuery != "offset=1&pageSize=50" {
		t.Errorf("default query = %q, want offset=1&pageSize=50", requests[0].URL.RawQuery)
	}
	wantQuery := "filters=%5B%7B%22status%22%3A%7B%22operator%22%3A%22%3D%22%2C%22values%22%3A%5B%22open%22%5D%7D%7D%5D&offset=2&pageSize=25"
	if requests[1].Method != http.MethodGet || requests[1].URL.Path != "/api/v3/projects/demo/work_packages" || requests[1].URL.RawQuery != wantQuery {
		t.Errorf("explicit request = %s %s?%s, want GET /api/v3/projects/demo/work_packages?%s", requests[1].Method, requests[1].URL.Path, requests[1].URL.RawQuery, wantQuery)
	}
}

func TestWorkPackageReadEndpoints(t *testing.T) {
	var requests []*http.Request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		switch r.URL.Path {
		case "/api/v3/work_packages/42":
			return endpointResponse(http.StatusOK, `{"id":42,"lockVersion":9,"_links":{"self":{"href":"/api/v3/work_packages/42"}},"instanceField":"kept"}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected path"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	got, err := client.GetWorkPackage(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetWorkPackage() error = %v", err)
	}
	if got["lockVersion"] != float64(9) || got["instanceField"] != "kept" {
		t.Fatalf("GetWorkPackage() = %#v, want lockVersion and unknown fields preserved", got)
	}
	links, ok := got["_links"].(map[string]any)
	if !ok || links["self"] == nil {
		t.Fatalf("GetWorkPackage() _links = %#v, want HAL links preserved", got["_links"])
	}
	if len(requests) != 1 || requests[0].Method != http.MethodGet || requests[0].URL.Path != "/api/v3/work_packages/42" || requests[0].URL.RawQuery != "" {
		t.Fatalf("request = %#v, want GET /api/v3/work_packages/42 without query", requests)
	}
}

func TestAvailabilityAndRevisionEndpoints(t *testing.T) {
	var requests []*http.Request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":7,"unknownField":"preserved"}]},"unknownTopLevel":true}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	tests := []struct {
		name      string
		call      func() (map[string]any, error)
		wantPath  string
		wantQuery string
	}{
		{
			name: "activities",
			call: func() (map[string]any, error) {
				return client.ListWorkPackageActivities(context.Background(), 10)
			},
			wantPath: "/api/v3/work_packages/10/activities", wantQuery: "offset=1&pageSize=30",
		},
		{
			name: "available projects",
			call: func() (map[string]any, error) {
				return client.ListWorkPackageAvailableProjects(context.Background(), 10)
			},
			wantPath: "/api/v3/work_packages/10/available_projects", wantQuery: "offset=1&pageSize=50",
		},
		{
			name: "relation candidates",
			call: func() (map[string]any, error) {
				return client.ListWorkPackageAvailableRelationCandidates(context.Background(), 10)
			},
			wantPath: "/api/v3/work_packages/10/available_relation_candidates", wantQuery: "offset=1&pageSize=50",
		},
		{
			name: "available watchers",
			call: func() (map[string]any, error) {
				return client.ListWorkPackageAvailableWatchers(context.Background(), 10)
			},
			wantPath: "/api/v3/work_packages/10/available_watchers", wantQuery: "offset=1&pageSize=50",
		},
		{
			name: "revisions",
			call: func() (map[string]any, error) {
				return client.ListWorkPackageRevisions(context.Background(), 10)
			},
			wantPath: "/api/v3/work_packages/10/revisions", wantQuery: "offset=1&pageSize=30",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.call()
			if err != nil || got["unknownTopLevel"] != true {
				t.Fatalf("call() = %#v, %v; want raw response preserved", got, err)
			}
			request := requests[len(requests)-1]
			if request.Method != http.MethodGet || request.URL.Path != tt.wantPath || request.URL.RawQuery != tt.wantQuery {
				t.Fatalf("request = %s %s?%s, want GET %s?%s", request.Method, request.URL.Path, request.URL.RawQuery, tt.wantPath, tt.wantQuery)
			}
		})
	}
}

func TestRevisionNotFoundAPIError(t *testing.T) {
	var calls int
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/api/v3/revisions/999" || r.URL.RawQuery != "" {
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected path"}`, r), nil
		}
		return endpointResponse(http.StatusNotFound, `{"message":"revision not found","errorIdentifier":"urn:revision-not-found","unknownField":"preserved"}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	got, err := client.GetRevision(context.Background(), 999)
	if got != nil {
		t.Fatalf("GetRevision() result = %#v, want nil on 404", got)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("GetRevision() error = %T, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusNotFound || apiErr.Message != "revision not found" || apiErr.ErrorIdentifier != "urn:revision-not-found" {
		t.Fatalf("GetRevision() APIError = %#v, want status/message/identifier preserved", apiErr)
	}
	if apiErr.Body["unknownField"] != "preserved" {
		t.Fatalf("GetRevision() APIError body = %#v, want unknown field preserved", apiErr.Body)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want exactly one request", calls)
	}
}

func TestQueriesAndLookupEndpoints(t *testing.T) {
	var requests []*http.Request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		body := `{"_type":"Collection","_embedded":{"elements":[{"id":7,"unknown":true}]}}`
		switch r.URL.Path {
		case "/api/v3/queries", "/api/v3/projects/demo/queries":
			return endpointResponse(http.StatusOK, body, r), nil
		case "/api/v3/queries/7":
			return endpointResponse(http.StatusOK, `{"id":7,"public":true,"unknown":true}`, r), nil
		case "/api/v3/queries/default":
			return endpointResponse(http.StatusOK, `{"id":9,"name":"global"}`, r), nil
		case "/api/v3/projects/demo/queries/default":
			return endpointResponse(http.StatusOK, `{"id":10,"name":"project"}`, r), nil
		case "/api/v3/priorities":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":3,"name":"High"}]}}`, r), nil
		case "/api/v3/projects/demo/categories":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":2,"name":"Backend"}]}}`, r), nil
		case "/api/v3/projects/demo/versions":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":5,"status":"open"}]}}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected path"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	ctx := context.Background()
	global, err := client.ListQueries(ctx, nil)
	if err != nil || global["_embedded"] == nil {
		t.Fatalf("ListQueries(global) = %#v, %v", global, err)
	}
	project, err := client.ListQueries(ctx, "demo", 25, 3)
	if err != nil || project["_embedded"] == nil {
		t.Fatalf("ListQueries(project) = %#v, %v", project, err)
	}
	query, err := client.GetQuery(ctx, 7)
	if err != nil || query["unknown"] != true {
		t.Fatalf("GetQuery() = %#v, %v", query, err)
	}
	defaultGlobal, err := client.GetDefaultQuery(ctx, nil)
	if err != nil || defaultGlobal["id"] != float64(9) {
		t.Fatalf("GetDefaultQuery(global) = %#v, %v", defaultGlobal, err)
	}
	defaultProject, err := client.GetDefaultQuery(ctx, "demo")
	if err != nil || defaultProject["id"] != float64(10) {
		t.Fatalf("GetDefaultQuery(project) = %#v, %v", defaultProject, err)
	}
	if _, err = client.ListPriorities(ctx); err != nil {
		t.Fatalf("ListPriorities() error = %v", err)
	}
	if _, err = client.ListCategoriesForProject(ctx, "demo"); err != nil {
		t.Fatalf("ListCategoriesForProject() error = %v", err)
	}
	if _, err = client.ListVersionsForProject(ctx, "demo"); err != nil {
		t.Fatalf("ListVersionsForProject() error = %v", err)
	}

	if len(requests) != 8 {
		t.Fatalf("requests = %d, want 8", len(requests))
	}
	if requests[0].URL.Path != "/api/v3/queries" || requests[0].URL.Query().Get("pageSize") != "50" || requests[0].URL.Query().Get("offset") != "1" {
		t.Errorf("global query request = %s?%s, want defaults", requests[0].URL.Path, requests[0].URL.RawQuery)
	}
	if requests[1].URL.Path != "/api/v3/projects/demo/queries" || requests[1].URL.RawQuery != "offset=3&pageSize=25" {
		t.Errorf("project query request = %s?%s, want exact project pagination", requests[1].URL.Path, requests[1].URL.RawQuery)
	}
	wantPaths := []string{
		"/api/v3/queries",
		"/api/v3/projects/demo/queries",
		"/api/v3/queries/7",
		"/api/v3/queries/default",
		"/api/v3/projects/demo/queries/default",
		"/api/v3/priorities",
		"/api/v3/projects/demo/categories",
		"/api/v3/projects/demo/versions",
	}
	for i, want := range wantPaths {
		if requests[i].Method != http.MethodGet || requests[i].URL.Path != want {
			t.Errorf("request %d = %s %s, want GET %s", i, requests[i].Method, requests[i].URL.Path, want)
		}
		if requests[i].Body != nil {
			body, readErr := io.ReadAll(requests[i].Body)
			if readErr != nil || len(body) != 0 {
				t.Errorf("request %d body = %q, %v; want empty", i, body, readErr)
			}
		}
	}
}
