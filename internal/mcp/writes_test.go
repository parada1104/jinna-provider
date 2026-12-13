package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

func TestWriteToolSchemasAreExplicitAndNonReadOnly(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		t.Fatal("schema inspection made an HTTP request")
		return nil, nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"work_package_form_create": {"project_id", "merge_json"},
		"work_package_create":      {"project_id", "type_id", "subject", "description", "merge_json", "dry_run"},
		"work_package_update":      {"work_package_id", "subject", "description", "status_id", "status_href", "merge_json", "dry_run"},
		"work_package_watchers_add": {
			"work_package_id", "user_id",
		},
		"work_package_watchers_remove": {
			"work_package_id", "user_id",
		},
		"work_package_relations_add": {
			"work_package_id", "to_work_package_id", "relation_type", "description", "lag",
		},
		"work_package_relations_remove": {"relation_id"},
		"work_package_relations_update": {"relation_id", "relation_type", "description", "lag"},
		"work_package_comment_create":   {"work_package_id", "comment", "notify"},
		"work_package_form_update":      {"work_package_id", "merge_json"},
		"time_entry_form_create":        {"merge_json"},
		"time_entry_form_update":        {"time_entry_id", "merge_json"},
		"time_entry_create":             {"hours", "spent_on", "project_id", "work_package_id", "activity_id", "comment", "merge_json", "dry_run"},
		"time_entry_update":             {"time_entry_id", "hours", "spent_on", "project_id", "work_package_id", "activity_id", "comment", "merge_json", "dry_run"},
		"time_entry_delete":             {"time_entry_id"},
	}
	for _, tool := range tools.Tools {
		properties, ok := want[tool.Name]
		if !ok {
			continue
		}
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint {
			t.Errorf("%s annotations = %#v, want mutating tool", tool.Name, tool.Annotations)
		}
		schema := marshalJSON(t, tool.InputSchema)
		for _, property := range properties {
			if !strings.Contains(schema, `"`+property+`"`) {
				t.Errorf("%s schema = %s, missing %s", tool.Name, schema, property)
			}
		}
		for _, forbidden := range []string{"url", "method", "body", "shell", "file", "token"} {
			if strings.Contains(schema, `"`+forbidden+`"`) {
				t.Errorf("%s schema = %s, exposes forbidden %s", tool.Name, schema, forbidden)
			}
		}
	}
}

func TestWorkPackageCreateDispatchesExactFormAndDynamicCommitSequence(t *testing.T) {
	type request struct {
		method string
		path   string
		body   map[string]any
	}
	var requests []request
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		decoded := map[string]any{}
		if len(body) != 0 {
			if err := json.Unmarshal(body, &decoded); err != nil {
				return nil, err
			}
		}
		requests = append(requests, request{method: r.Method, path: r.URL.Path, body: decoded})
		switch len(requests) {
		case 1:
			return jsonResponse(http.StatusOK, `{"_embedded":{"payload":{"serverField":"kept","_links":{"self":{"href":"/api/v3/work_packages/1"}}}}}`), nil
		case 2:
			return jsonResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/custom/commit","method":"post"}},"_embedded":{"payload":{"subject":"from-overlay","serverField":"kept"},"validationErrors":{}},"unknownForm":true}`), nil
		case 3:
			return jsonResponse(http.StatusOK, `{"id":99,"unknownResult":true}`), nil
		default:
			return jsonResponse(http.StatusInternalServerError, `{"message":"unexpected"}`), nil
		}
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "work_package_create",
		Arguments: map[string]any{
			"project_id":  1,
			"type_id":     2,
			"subject":     "from-flags",
			"description": "details",
			"merge_json": map[string]any{
				"subject": "from-overlay",
			},
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("create result = %#v, %v", result, err)
	}
	if got := result.StructuredContent.(map[string]any)["unknownResult"]; got != true {
		t.Fatalf("result = %#v, want raw commit response", result.StructuredContent)
	}
	if len(requests) != 3 {
		t.Fatalf("request count = %d, want bootstrap, validation, commit", len(requests))
	}
	if requests[0].method != http.MethodPost || requests[0].path != "/api/v3/projects/1/work_packages/form" || len(requests[0].body) != 0 {
		t.Fatalf("bootstrap request = %#v", requests[0])
	}
	if requests[1].method != http.MethodPost || requests[1].path != "/api/v3/projects/1/work_packages/form" {
		t.Fatalf("validation request = %#v", requests[1])
	}
	if requests[1].body["subject"] != "from-overlay" || requests[1].body["serverField"] != "kept" {
		t.Fatalf("validation body = %#v", requests[1].body)
	}
	if requests[2].method != http.MethodPost || requests[2].path != "/api/v3/custom/commit" {
		t.Fatalf("commit request = %#v, want dynamic commit", requests[2])
	}
}

func TestWorkPackageCreateDryRunDoesNotCommit(t *testing.T) {
	var calls []string
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch len(calls) {
		case 1:
			return jsonResponse(http.StatusOK, `{"_embedded":{"payload":{"_links":{}}}}`), nil
		case 2:
			return jsonResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/must-not-call"}},"_embedded":{"validationErrors":{}}}`), nil
		default:
			return jsonResponse(http.StatusInternalServerError, `{"message":"commit must not be called"}`), nil
		}
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "work_package_create",
		Arguments: map[string]any{"project_id": 1, "type_id": 2, "subject": "subject", "dry_run": true},
	})
	if err != nil || result.IsError {
		t.Fatalf("dry-run result = %#v, %v", result, err)
	}
	if result.StructuredContent.(map[string]any)["_type"] != "Form" {
		t.Fatalf("dry-run result = %#v, want form", result.StructuredContent)
	}
	if !reflect.DeepEqual(calls, []string{
		"POST /api/v3/projects/1/work_packages/form",
		"POST /api/v3/projects/1/work_packages/form",
	}) {
		t.Fatalf("calls = %v, want no commit", calls)
	}
}

func TestWorkPackageUpdateUsesLockVersionAndDryRunSkipsPatch(t *testing.T) {
	var calls []string
	var formBody map[string]any
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Body != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			if len(body) > 0 {
				if err := json.Unmarshal(body, &formBody); err != nil {
					return nil, err
				}
			}
		}
		switch len(calls) {
		case 1:
			return jsonResponse(http.StatusOK, `{"lockVersion":3}`), nil
		case 2:
			return jsonResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/custom/update"}},"_embedded":{"payload":{"lockVersion":3},"validationErrors":{}}}`), nil
		default:
			return jsonResponse(http.StatusInternalServerError, `{"message":"patch must not be called"}`), nil
		}
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name: "work_package_update",
		Arguments: map[string]any{
			"work_package_id": 5,
			"subject":         "updated",
			"status_href":     "/api/v3/statuses/custom",
			"dry_run":         true,
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("update dry-run result = %#v, %v", result, err)
	}
	if formBody["lockVersion"] != float64(3) || formBody["subject"] != "updated" {
		t.Fatalf("form body = %#v, want lockVersion and subject", formBody)
	}
	if !reflect.DeepEqual(calls, []string{
		"GET /api/v3/work_packages/5",
		"POST /api/v3/work_packages/5/form",
	}) {
		t.Fatalf("calls = %v, want GET then form POST", calls)
	}
}

func TestWorkPackageUpdateRequiresAnUpdateField(t *testing.T) {
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		t.Fatal("empty update made an HTTP request")
		return nil, errors.New("unexpected request")
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "work_package_update",
		Arguments: map[string]any{"work_package_id": 5},
	})
	if err != nil || !result.IsError || !strings.Contains(marshalJSON(t, result), "at least one update field") {
		t.Fatalf("result = %#v, %v; want no-op update validation error", result, err)
	}
}

func TestWorkPackageUpdateMissingLockVersionReturnsStructuredErrorWithoutForm(t *testing.T) {
	var calls int
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		return jsonResponse(http.StatusOK, `{"id":5}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "work_package_update",
		Arguments: map[string]any{"work_package_id": 5, "subject": "updated"},
	})
	if err != nil || !result.IsError {
		t.Fatalf("result = %#v, %v; want tool error", result, err)
	}
	encoded := marshalJSON(t, result)
	if !strings.Contains(encoded, "lockVersion") || calls != 1 {
		t.Fatalf("result = %s, calls = %d; want lockVersion error and GET only", encoded, calls)
	}
}

func TestWorkPackageFormCreateDispatchesNamedMergeJSONOnly(t *testing.T) {
	var body map[string]any
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		encoded, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(encoded, &body)
		return jsonResponse(http.StatusOK, `{"_type":"Form","unknown":"retained"}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "work_package_form_create",
		Arguments: map[string]any{"project_id": "demo", "merge_json": map[string]any{"subject": "draft"}},
	})
	if err != nil || result.IsError {
		t.Fatalf("form result = %#v, %v", result, err)
	}
	if !reflect.DeepEqual(body, map[string]any{"subject": "draft"}) {
		t.Fatalf("form body = %#v", body)
	}
	if result.StructuredContent.(map[string]any)["unknown"] != "retained" {
		t.Fatalf("form result = %#v, want unknown field", result.StructuredContent)
	}
}

func TestWatcherAndRelationMutationsUseExactPathsAndRelationBody(t *testing.T) {
	type request struct {
		method string
		path   string
		body   string
	}
	var requests []request
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		var body []byte
		var err error
		if r.Body != nil {
			body, err = io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
		}
		requests = append(requests, request{method: r.Method, path: r.URL.Path, body: string(body)})
		return jsonResponse(http.StatusOK, `{"ok":true}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	calls := []struct {
		name string
		args map[string]any
	}{
		{"work_package_watchers_add", map[string]any{"work_package_id": 10, "user_id": 2}},
		{"work_package_watchers_remove", map[string]any{"work_package_id": 10, "user_id": 2}},
		{"work_package_relations_add", map[string]any{"work_package_id": 10, "to_work_package_id": 99, "relation_type": "follows"}},
		{"work_package_relations_remove", map[string]any{"relation_id": 13}},
	}
	for _, call := range calls {
		result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil || result.IsError {
			t.Fatalf("%s result = %#v, %v", call.name, result, err)
		}
	}
	want := []request{
		{http.MethodPost, "/api/v3/work_packages/10/watchers/2", ""},
		{http.MethodDelete, "/api/v3/work_packages/10/watchers/2", ""},
		{http.MethodPost, "/api/v3/work_packages/10/relations", `{"_links":{"to":{"href":"/api/v3/work_packages/99"}},"type":"follows"}`},
		{http.MethodDelete, "/api/v3/relations/13", ""},
	}
	if !reflect.DeepEqual(requests, want) {
		t.Fatalf("requests = %#v, want %#v", requests, want)
	}
}

func TestWriteValidationAndErrorsPreserveRedactedHALWithoutRetry(t *testing.T) {
	const token = "write-secret-token"
	var calls int
	client := newTestClientWithToken(t, token, func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return jsonResponse(http.StatusOK, `{"_embedded":{"payload":{"server":"kept"}}}`), nil
		}
		return jsonResponse(http.StatusOK, `{"_type":"Form","unknownForm":true,"_embedded":{"payload":{"server":"kept"},"validationErrors":{"subject":{"message":"bad write-secret-token"}}}}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "work_package_create",
		Arguments: map[string]any{"project_id": 1, "type_id": 2, "subject": "subject"},
	})
	if err != nil || !result.IsError {
		t.Fatalf("validation result = %#v, %v; want tool error", result, err)
	}
	encoded := marshalJSON(t, result)
	for _, expected := range []string{"validationErrors", "unknownForm", "server", "[REDACTED]"} {
		if !strings.Contains(encoded, expected) {
			t.Fatalf("validation result = %s, missing %q", encoded, expected)
		}
	}
	if strings.Contains(encoded, token) {
		t.Fatalf("validation result leaked token: %s", encoded)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want bootstrap and validation only", calls)
	}
}

func TestWriteUnknownFieldsAreRejectedBeforeHTTP(t *testing.T) {
	client := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		t.Fatal("unknown fields made an HTTP request")
		return nil, errors.New("unexpected request")
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	for _, name := range []string{
		"work_package_form_create",
		"work_package_create",
		"work_package_update",
		"work_package_watchers_add",
		"work_package_watchers_remove",
		"work_package_relations_add",
		"work_package_relations_remove",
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

func TestWriteToolErrorBoundsCompleteDetailsAndPreservesAPIIdentity(t *testing.T) {
	const token = "mcp-bound-secret"
	body := map[string]any{
		"message":         "request failed [REDACTED]",
		"errorIdentifier": "urn:mcp:[REDACTED]",
		"large":           strings.Repeat("x", 2*4096),
	}
	apiErr := &openproject.APIError{
		StatusCode:      413,
		Message:         "request failed [REDACTED]",
		ErrorIdentifier: "urn:mcp:[REDACTED]",
		Body:            body,
		RawBody:         strings.Repeat("raw [REDACTED] ", 4096),
	}

	_, structured, err := writeToolError(apiErr)
	if err != nil {
		t.Fatal(err)
	}
	errorObject, ok := structured["error"].(map[string]any)
	if !ok {
		t.Fatalf("structured error = %#v, want error object", structured)
	}
	details, ok := errorObject["details"].(map[string]any)
	if !ok {
		t.Fatalf("error details = %#v, want details object", errorObject["details"])
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > 4096 {
		t.Fatalf("MCP details size = %d, want <= 4096", len(encoded))
	}
	if details["statusCode"] != 413 || details["errorIdentifier"] != "urn:mcp:[REDACTED]" {
		t.Fatalf("MCP details identity = %#v, want status and identifier", details)
	}
	if !strings.Contains(details["message"].(string), "request failed [REDACTED]") {
		t.Fatalf("MCP details message = %#v, want redacted message", details["message"])
	}
	if strings.Contains(string(encoded), token) {
		t.Fatalf("MCP details leaked token: %s", encoded)
	}
}

func TestWriteErrorKindsAreStructured(t *testing.T) {
	if _, _, err := writeToolResponse(nil, &openproject.TransportError{Operation: "GET", URL: "https://op.example.test", Cause: errors.New("offline")}); err != nil {
		t.Fatalf("writeToolResponse() returned host error = %v", err)
	}
}
