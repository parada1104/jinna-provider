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

func TestAPIv3ParityUpdatedReadTools(t *testing.T) {
	t.Run("projects_list with filters", func(t *testing.T) {
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			return jsonResponse(http.StatusOK, `{"_embedded":{"elements":[]}}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "projects_list",
			Arguments: map[string]any{
				"filters":   []any{map[string]any{"active": map[string]any{"operator": "=", "values": []any{"t"}}}},
				"page_size": 10,
				"offset":    2,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("projects_list = %#v, %v", res, err)
		}
		q := gotReq.URL.Query()
		if gotReq.URL.Path != "/api/v3/projects" || q.Get("pageSize") != "10" || q.Get("offset") != "2" || !strings.Contains(q.Get("filters"), `"active"`) {
			t.Fatalf("request = %s?%s", gotReq.URL.Path, gotReq.URL.RawQuery)
		}
	})

	t.Run("work_packages_list global", func(t *testing.T) {
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			return jsonResponse(http.StatusOK, `{"_embedded":{"elements":[]}}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "work_packages_list",
			Arguments: map[string]any{
				"filters":   []any{map[string]any{"status": map[string]any{"operator": "=", "values": []any{"open"}}}},
				"page_size": 15,
				"offset":    3,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("work_packages_list = %#v, %v", res, err)
		}
		q := gotReq.URL.Query()
		if gotReq.URL.Path != "/api/v3/work_packages" || q.Get("pageSize") != "15" || q.Get("offset") != "3" || !strings.Contains(q.Get("filters"), `"status"`) {
			t.Fatalf("request = %s?%s", gotReq.URL.Path, gotReq.URL.RawQuery)
		}
	})

	t.Run("versions_list global with filters", func(t *testing.T) {
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			return jsonResponse(http.StatusOK, `{"_embedded":{"elements":[]}}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "versions_list",
			Arguments: map[string]any{
				"filters": []any{map[string]any{"sharing": map[string]any{"operator": "=", "values": []any{"system"}}}},
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("versions_list = %#v, %v", res, err)
		}
		if gotReq.URL.Path != "/api/v3/versions" || !strings.Contains(gotReq.URL.Query().Get("filters"), `"sharing"`) {
			t.Fatalf("request = %s?%s", gotReq.URL.Path, gotReq.URL.RawQuery)
		}
	})

	t.Run("versions_list project_id with filters rejected", func(t *testing.T) {
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP call")
			return nil, nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "versions_list",
			Arguments: map[string]any{
				"project_id": "demo",
				"filters":    []any{map[string]any{"sharing": map[string]any{"operator": "=", "values": []any{"system"}}}},
			},
		})
		if err == nil && (res == nil || !res.IsError) {
			t.Fatalf("expected error, got %#v", res)
		}
		if err != nil && !strings.Contains(err.Error(), "filters is only supported for global versions_list without project_id") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("types_list global", func(t *testing.T) {
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			return jsonResponse(http.StatusOK, `{"_embedded":{"elements":[]}}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "types_list",
			Arguments: map[string]any{},
		})
		if err != nil || res.IsError {
			t.Fatalf("types_list = %#v, %v", res, err)
		}
		if gotReq.URL.Path != "/api/v3/types" {
			t.Fatalf("path = %s, want /api/v3/types", gotReq.URL.Path)
		}
	})

	t.Run("users_list global with filters and pagination", func(t *testing.T) {
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			return jsonResponse(http.StatusOK, `{"_embedded":{"elements":[]}}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "users_list",
			Arguments: map[string]any{
				"filters":   []any{map[string]any{"status": map[string]any{"operator": "=", "values": []any{"active"}}}},
				"page_size": 20,
				"offset":    2,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("users_list = %#v, %v", res, err)
		}
		q := gotReq.URL.Query()
		if gotReq.URL.Path != "/api/v3/users" || q.Get("pageSize") != "20" || q.Get("offset") != "2" || !strings.Contains(q.Get("filters"), `"status"`) {
			t.Fatalf("request = %s?%s", gotReq.URL.Path, gotReq.URL.RawQuery)
		}
	})

	t.Run("users_list project_id with filters or pagination rejected", func(t *testing.T) {
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP call")
			return nil, nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		for _, args := range []map[string]any{
			{"project_id": "demo", "filters": []any{map[string]any{"status": map[string]any{"operator": "=", "values": []any{"active"}}}}},
			{"project_id": "demo", "page_size": 10},
			{"project_id": "demo", "offset": 2},
		} {
			res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
				Name:      "users_list",
				Arguments: args,
			})
			if err == nil && (res == nil || !res.IsError) {
				t.Fatalf("expected error for %#v, got %#v", args, res)
			}
			if err != nil && !strings.Contains(err.Error(), "filters, page_size, and offset are only supported for global users_list without project_id") {
				t.Fatalf("unexpected error: %v", err)
			}
		}
	})
}

func TestAPIv3ParityNewReadTools(t *testing.T) {
	tests := []struct {
		name     string
		args     map[string]any
		path     string
		pageSize string
		offset   string
		query    map[string]string
	}{
		{
			name: "work_package_relation_get",
			args: map[string]any{"relation_id": 19},
			path: "/api/v3/relations/19",
		},
		{
			name: "time_entry_activity_get",
			args: map[string]any{"activity_id": 3},
			path: "/api/v3/time_entries/activities/3",
		},
		{
			name: "time_entry_schema_get",
			args: map[string]any{},
			path: "/api/v3/time_entries/schema",
		},
		{
			name:     "portfolios_list",
			args:     map[string]any{"filters": []any{map[string]any{"name": map[string]any{"operator": "~", "values": []any{"core"}}}}, "page_size": 12, "offset": 2},
			path:     "/api/v3/portfolios",
			pageSize: "12",
			offset:   "2",
		},
		{
			name: "portfolio_get",
			args: map[string]any{"portfolio_id": "p-1"},
			path: "/api/v3/portfolios/p-1",
		},
		{
			name:     "programs_list",
			args:     map[string]any{"page_size": 8, "offset": 1},
			path:     "/api/v3/programs",
			pageSize: "8",
			offset:   "1",
		},
		{
			name: "program_get",
			args: map[string]any{"program_id": 7},
			path: "/api/v3/programs/7",
		},
		{
			name:     "labels_list",
			args:     map[string]any{"page_size": 5, "offset": 3},
			path:     "/api/v3/labels",
			pageSize: "5",
			offset:   "3",
		},
		{
			name: "label_get",
			args: map[string]any{"label_id": 11},
			path: "/api/v3/labels/11",
		},
		{
			name: "custom_field_get",
			args: map[string]any{"custom_field_id": 4},
			path: "/api/v3/custom_fields/4",
		},
		{
			name:  "custom_field_items_list",
			args:  map[string]any{"custom_field_id": 4, "parent": 2, "depth": 1, "filters": []any{map[string]any{"name": map[string]any{"operator": "=", "values": []any{"A"}}}}},
			path:  "/api/v3/custom_fields/4/items",
			query: map[string]string{"parent": "2", "depth": "1"},
		},
		{
			name: "custom_field_item_get",
			args: map[string]any{"item_id": 22},
			path: "/api/v3/custom_field_items/22",
		},
		{
			name: "custom_option_get",
			args: map[string]any{"custom_option_id": 33},
			path: "/api/v3/custom_options/33",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var gotReq *http.Request
			client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
				mu.Lock()
				gotReq = r.Clone(r.Context())
				mu.Unlock()
				return jsonResponse(http.StatusOK, `{"ok":true}`), nil
			})
			session, closeSession := connectTestSession(t, client)
			defer closeSession()

			res, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: tc.name, Arguments: tc.args})
			if err != nil || res.IsError {
				t.Fatalf("%s = %#v, %v", tc.name, res, err)
			}
			mu.Lock()
			req := gotReq
			mu.Unlock()
			if req == nil || req.Method != http.MethodGet || req.URL.Path != tc.path {
				t.Fatalf("request = %#v, want GET %s", req, tc.path)
			}
			q := req.URL.Query()
			if tc.pageSize != "" && q.Get("pageSize") != tc.pageSize {
				t.Errorf("pageSize = %q, want %q", q.Get("pageSize"), tc.pageSize)
			}
			if tc.offset != "" && q.Get("offset") != tc.offset {
				t.Errorf("offset = %q, want %q", q.Get("offset"), tc.offset)
			}
			for k, v := range tc.query {
				if q.Get(k) != v {
					t.Errorf("query[%s] = %q, want %q", k, q.Get(k), v)
				}
			}
		})
	}
}

func TestAPIv3ParityWriteTools(t *testing.T) {
	t.Run("work_package_relations_add with description and lag", func(t *testing.T) {
		var body map[string]any
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			return jsonResponse(http.StatusCreated, `{"id":55}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "work_package_relations_add",
			Arguments: map[string]any{
				"work_package_id":    10,
				"to_work_package_id": 20,
				"relation_type":      "follows",
				"description":        "waits for API",
				"lag":                3,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("result = %#v, %v", res, err)
		}
		if gotReq.Method != http.MethodPost || gotReq.URL.Path != "/api/v3/work_packages/10/relations" {
			t.Fatalf("request = %s %s", gotReq.Method, gotReq.URL.Path)
		}
		if body["description"] != "waits for API" || body["lag"] != float64(3) || body["type"] != "follows" {
			t.Fatalf("body = %#v", body)
		}
	})

	t.Run("work_package_relations_update", func(t *testing.T) {
		var body map[string]any
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			return jsonResponse(http.StatusOK, `{"id":55}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "work_package_relations_update",
			Arguments: map[string]any{
				"relation_id":   55,
				"relation_type": "precedes",
				"description":   "updated",
				"lag":           1,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("result = %#v, %v", res, err)
		}
		if gotReq.Method != http.MethodPatch || gotReq.URL.Path != "/api/v3/relations/55" {
			t.Fatalf("request = %s %s", gotReq.Method, gotReq.URL.Path)
		}
		if body["type"] != "precedes" || body["description"] != "updated" || body["lag"] != float64(1) {
			t.Fatalf("body = %#v", body)
		}
	})

	t.Run("work_package_relations_update validation errors", func(t *testing.T) {
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP request")
			return nil, nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		for _, args := range []map[string]any{
			{"relation_id": 55},
			{"relation_id": 55, "relation_type": "   "},
		} {
			res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
				Name:      "work_package_relations_update",
				Arguments: args,
			})
			if err != nil || !res.IsError {
				t.Fatalf("expected tool error for %#v, got %#v, %v", args, res, err)
			}
		}
	})

	t.Run("work_package_comment_create", func(t *testing.T) {
		var body map[string]any
		var gotReq *http.Request
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			gotReq = r.Clone(r.Context())
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			return jsonResponse(http.StatusCreated, `{"id":101}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "work_package_comment_create",
			Arguments: map[string]any{
				"work_package_id": 42,
				"comment":         "Looks good",
				"notify":          false,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("result = %#v, %v", res, err)
		}
		if gotReq.Method != http.MethodPost || gotReq.URL.Path != "/api/v3/work_packages/42/activities" || gotReq.URL.Query().Get("notify") != "false" {
			t.Fatalf("request = %s %s?%s", gotReq.Method, gotReq.URL.Path, gotReq.URL.RawQuery)
		}
		commentObj, ok := body["comment"].(map[string]any)
		if !ok || commentObj["raw"] != "Looks good" {
			t.Fatalf("body = %#v", body)
		}
	})

	t.Run("work_package_comment_create rejects empty comment", func(t *testing.T) {
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			t.Fatal("unexpected HTTP request")
			return nil, nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "work_package_comment_create",
			Arguments: map[string]any{"work_package_id": 42, "comment": "  "},
		})
		if err != nil || !res.IsError {
			t.Fatalf("expected tool error, got %#v, %v", res, err)
		}
	})

	t.Run("form update and time entry form tools", func(t *testing.T) {
		type req struct {
			method string
			path   string
			body   map[string]any
		}
		var reqs []req
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			decoded := map[string]any{}
			if r.Body != nil {
				raw, _ := io.ReadAll(r.Body)
				if len(raw) > 0 {
					_ = json.Unmarshal(raw, &decoded)
				}
			}
			reqs = append(reqs, req{r.Method, r.URL.Path, decoded})
			if r.Method == http.MethodGet && r.URL.Path == "/api/v3/work_packages/9" {
				return jsonResponse(http.StatusOK, `{"id":9,"lockVersion":4}`), nil
			}
			return jsonResponse(http.StatusOK, `{"_type":"Form"}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		calls := []struct {
			name string
			args map[string]any
		}{
			{"work_package_form_update", map[string]any{"work_package_id": 9, "merge_json": map[string]any{"subject": "x"}}},
			{"work_package_form_update", map[string]any{"work_package_id": 9, "merge_json": map[string]any{"lockVersion": 0, "subject": "explicit"}}},
			{"time_entry_form_create", map[string]any{}},
			{"time_entry_form_update", map[string]any{"time_entry_id": 12, "merge_json": map[string]any{"hours": "PT2H"}}},
		}
		for _, c := range calls {
			res, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: c.name, Arguments: c.args})
			if err != nil || res.IsError {
				t.Fatalf("%s = %#v, %v", c.name, res, err)
			}
		}
		if len(reqs) != 5 {
			t.Fatalf("reqs = %d (%#v), want 5", len(reqs), reqs)
		}
		if reqs[0].method != http.MethodGet || reqs[0].path != "/api/v3/work_packages/9" {
			t.Fatalf("req[0] = %#v", reqs[0])
		}
		if reqs[1].method != http.MethodPost || reqs[1].path != "/api/v3/work_packages/9/form" || reqs[1].body["lockVersion"] != float64(4) || reqs[1].body["subject"] != "x" {
			t.Fatalf("req[1] = %#v", reqs[1])
		}
		if reqs[2].method != http.MethodPost || reqs[2].path != "/api/v3/work_packages/9/form" || reqs[2].body["lockVersion"] != float64(0) || reqs[2].body["subject"] != "explicit" {
			t.Fatalf("req[2] = %#v", reqs[2])
		}
		if reqs[3].path != "/api/v3/time_entries/form" || len(reqs[3].body) != 0 {
			t.Fatalf("req[3] = %#v", reqs[3])
		}
		if reqs[4].path != "/api/v3/time_entries/12/form" || reqs[4].body["hours"] != "PT2H" {
			t.Fatalf("req[4] = %#v", reqs[4])
		}
	})

	t.Run("time_entry_create commit and dry_run", func(t *testing.T) {
		var calls []string
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			switch len(calls) {
			case 1:
				return jsonResponse(http.StatusOK, `{"_embedded":{"payload":{"_links":{}}}}`), nil
			case 2:
				return jsonResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/time_entries"}},"_embedded":{"payload":{"hours":"PT1H"},"validationErrors":{}}}`), nil
			case 3:
				return jsonResponse(http.StatusCreated, `{"id":77}`), nil
			default:
				return jsonResponse(http.StatusInternalServerError, `{}`), nil
			}
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name: "time_entry_create",
			Arguments: map[string]any{
				"hours":           "PT1H",
				"spent_on":        "2026-04-01",
				"project_id":      1,
				"work_package_id": 2,
				"activity_id":     3,
				"comment":         "work",
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("create = %#v, %v", res, err)
		}
		if !reflect.DeepEqual(calls, []string{
			"POST /api/v3/time_entries/form",
			"POST /api/v3/time_entries/form",
			"POST /api/v3/time_entries",
		}) {
			t.Fatalf("calls = %v", calls)
		}

		calls = nil
		res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_create",
			Arguments: map[string]any{"hours": "PT1H", "dry_run": true},
		})
		if err != nil || res.IsError {
			t.Fatalf("dry_run = %#v, %v", res, err)
		}
		if !reflect.DeepEqual(calls, []string{
			"POST /api/v3/time_entries/form",
			"POST /api/v3/time_entries/form",
		}) {
			t.Fatalf("dry_run calls = %v", calls)
		}
	})

	t.Run("time_entry_create validation and token redaction", func(t *testing.T) {
		const token = "te-secret-token"
		client := newTestClientWithToken(t, token, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/v3/time_entries/form" {
				return jsonResponse(http.StatusUnauthorized, `{"message":"bad te-secret-token"}`), nil
			}
			return jsonResponse(http.StatusOK, `{}`), nil
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		// Missing hours and merge_json -> error before HTTP
		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_create",
			Arguments: map[string]any{"spent_on": "2026-04-01"},
		})
		if err != nil || !res.IsError {
			t.Fatalf("expected missing hours error, got %#v, %v", res, err)
		}

		// Empty identifier -> error before HTTP
		res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_create",
			Arguments: map[string]any{"hours": "PT1H", "project_id": "  "},
		})
		if err != nil || !res.IsError {
			t.Fatalf("expected empty project_id error, got %#v, %v", res, err)
		}

		// Token redaction
		res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_create",
			Arguments: map[string]any{"hours": "PT1H"},
		})
		if err != nil || !res.IsError {
			t.Fatalf("expected auth error, got %#v, %v", res, err)
		}
		encoded := marshalJSON(t, res)
		if strings.Contains(encoded, token) {
			t.Fatalf("leaked token in %s", encoded)
		}
	})

	t.Run("time_entry_update and time_entry_delete", func(t *testing.T) {
		var calls []string
		client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			switch r.Method + " " + r.URL.Path {
			case "POST /api/v3/time_entries/8/form":
				return jsonResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/time_entries/8"}},"_embedded":{"payload":{"hours":"PT3H"},"validationErrors":{}}}`), nil
			case "PATCH /api/v3/time_entries/8":
				return jsonResponse(http.StatusOK, `{"id":8}`), nil
			case "DELETE /api/v3/time_entries/8":
				return jsonResponse(http.StatusNoContent, ``), nil
			default:
				return jsonResponse(http.StatusInternalServerError, `{}`), nil
			}
		})
		session, closeSession := connectTestSession(t, client)
		defer closeSession()

		// Missing update fields
		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_update",
			Arguments: map[string]any{"time_entry_id": 8},
		})
		if err != nil || !res.IsError {
			t.Fatalf("expected missing update fields error, got %#v, %v", res, err)
		}

		// Update commit
		res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_update",
			Arguments: map[string]any{"time_entry_id": 8, "hours": "PT3H"},
		})
		if err != nil || res.IsError {
			t.Fatalf("update = %#v, %v", res, err)
		}

		// Delete
		res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      "time_entry_delete",
			Arguments: map[string]any{"time_entry_id": 8},
		})
		if err != nil || res.IsError {
			t.Fatalf("delete = %#v, %v", res, err)
		}

		if !reflect.DeepEqual(calls, []string{
			"POST /api/v3/time_entries/8/form",
			"PATCH /api/v3/time_entries/8",
			"DELETE /api/v3/time_entries/8",
		}) {
			t.Fatalf("calls = %v", calls)
		}
	})
}

func TestAPIv3ParityUnknownFieldsRejected(t *testing.T) {
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		t.Fatal("unknown fields made an HTTP request")
		return nil, errors.New("unexpected")
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	for _, name := range []string{
		"work_package_relation_get",
		"time_entry_activity_get",
		"time_entry_schema_get",
		"portfolios_list",
		"portfolio_get",
		"programs_list",
		"program_get",
		"labels_list",
		"label_get",
		"custom_field_get",
		"custom_field_items_list",
		"custom_field_item_get",
		"custom_option_get",
		"work_package_relations_update",
		"work_package_comment_create",
		"work_package_form_update",
		"time_entry_form_create",
		"time_entry_form_update",
		"time_entry_create",
		"time_entry_update",
		"time_entry_delete",
	} {
		_, err := session.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      name,
			Arguments: map[string]any{"url": "https://arbitrary.invalid"},
		})
		if err == nil {
			t.Fatalf("%s unknown argument error = nil", name)
		}
	}
}

func TestTimeEntryMCPRejectsBlankHoursAndSpentOnBeforeHTTP(t *testing.T) {
	called := false
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("blank time entry field made an HTTP request")
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{name: "create blank hours with merge_json", tool: "time_entry_create", args: map[string]any{"hours": "   ", "merge_json": map[string]any{"hours": "PT1H"}}},
		{name: "create blank spent_on", tool: "time_entry_create", args: map[string]any{"hours": "PT2H", "spent_on": ""}},
		{name: "update blank hours", tool: "time_entry_update", args: map[string]any{"time_entry_id": 8, "hours": ""}},
		{name: "update blank spent_on", tool: "time_entry_update", args: map[string]any{"time_entry_id": 8, "spent_on": "  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(context.Background(), &sdk.CallToolParams{
				Name:      tc.tool,
				Arguments: tc.args,
			})
			if err != nil {
				t.Fatalf("CallTool() unexpected protocol error = %v", err)
			}
			if !res.IsError {
				t.Fatalf("CallTool() IsError = false, want tool error for %#v", tc.args)
			}
			if called {
				t.Fatalf("CallTool(%s) made an unexpected HTTP request", tc.tool)
			}
		})
	}
}
