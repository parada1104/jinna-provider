package openproject

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/parada1104/jinna-provider/internal/config"
)

func TestDeepMergeJSONPreservesNestedObjectsAndMergesLinksByRelation(t *testing.T) {
	base := map[string]any{
		"subject":     "from-server",
		"description": map[string]any{"format": "textile", "raw": "server", "unknown": true},
		"_links": map[string]any{
			"self":   map[string]any{"href": "/api/v3/work_packages/1", "title": "self"},
			"status": map[string]any{"href": "/api/v3/statuses/1"},
		},
		"serverOnly": map[string]any{"nested": "kept"},
	}
	updates := map[string]any{
		"subject":     "from-json",
		"description": map[string]any{"raw": "overlay"},
		"_links": map[string]any{
			"status": map[string]any{"href": "/api/v3/statuses/7"},
			"type":   map[string]any{"href": "/api/v3/types/2"},
		},
	}

	got := DeepMergeJSON(base, updates)
	want := map[string]any{
		"subject":     "from-json",
		"description": map[string]any{"format": "textile", "raw": "overlay", "unknown": true},
		"_links": map[string]any{
			"self":   map[string]any{"href": "/api/v3/work_packages/1", "title": "self"},
			"status": map[string]any{"href": "/api/v3/statuses/7"},
			"type":   map[string]any{"href": "/api/v3/types/2"},
		},
		"serverOnly": map[string]any{"nested": "kept"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DeepMergeJSON() = %#v, want %#v", got, want)
	}
	if base["subject"] != "from-server" {
		t.Fatal("DeepMergeJSON mutated its base input")
	}
}

func TestParseJSONOverlayRequiresObject(t *testing.T) {
	for _, tt := range []struct {
		name string
		raw  string
		want map[string]any
		err  bool
	}{
		{name: "object", raw: `{"subject":"from-json"}`, want: map[string]any{"subject": "from-json"}},
		{name: "invalid", raw: `{"subject":`, err: true},
		{name: "array", raw: `[]`, err: true},
		{name: "scalar", raw: `"subject"`, err: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseJSONOverlay([]byte(tt.raw))
			if tt.err {
				if err == nil {
					t.Fatal("ParseJSONOverlay() error = nil, want error")
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseJSONOverlay() = %#v, %v; want %#v", got, err, tt.want)
			}
		})
	}
}

func TestExtractValidationErrorsAndResolveCommitHref(t *testing.T) {
	form := map[string]any{
		"_links": map[string]any{"commit": map[string]any{"href": "/api/v3/custom/work_packages"}},
		"_embedded": map[string]any{
			"validationErrors": map[string]any{"subject": map[string]any{"message": "required"}},
		},
	}
	validationErrors := ExtractValidationErrors(form)
	if validationErrors["subject"] == nil {
		t.Fatalf("ExtractValidationErrors() = %#v, want subject error", validationErrors)
	}
	client, err := NewClient(testConfig(config.AuthBasic))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	got, err := client.ResolveCommitHref(form)
	if err != nil || got != "https://op.example.test/api/v3/custom/work_packages" {
		t.Fatalf("ResolveCommitHref() = %q, %v", got, err)
	}
}

func TestCreateWorkPackageFormCommitFlowPreservesPayloadAndUsesDynamicCommit(t *testing.T) {
	type request struct {
		method string
		path   string
		body   map[string]any
	}
	var requests []request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			return nil, readErr
		}
		var decoded map[string]any
		if len(body) > 0 {
			if err := json.Unmarshal(body, &decoded); err != nil {
				return nil, err
			}
		}
		requests = append(requests, request{method: r.Method, path: r.URL.Path, body: decoded})
		switch len(requests) {
		case 1:
			return endpointResponse(http.StatusOK, `{"_type":"Form","_embedded":{"payload":{"_links":{"self":{"href":"/api/v3/work_packages/1"}},"serverField":"kept"},"validationErrors":{"subject":{}}},"unknownForm":true}`, r), nil
		case 2:
			return endpointResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/custom/commit","method":"post"}},"_embedded":{"payload":{"subject":"from-json","description":{"format":"markdown","raw":"**details**"},"_links":{"self":{"href":"/api/v3/work_packages/1"},"type":{"href":"/api/v3/types/2"},"project":{"href":"/api/v3/projects/1"},"status":{"href":"/api/v3/statuses/7"}},"serverField":"kept","unknownPayload":42},"validationErrors":{}},"unknownForm":true}`, r), nil
		case 3:
			return endpointResponse(http.StatusOK, `{"id":99,"subject":"from-json","unknownResult":true}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	description := "**details**"
	got, err := client.CreateWorkPackage(context.Background(), 1, 2, "from-flags", &description, map[string]any{
		"subject": "from-json",
		"_links":  map[string]any{"status": map[string]any{"href": "/api/v3/statuses/7"}},
	}, false)
	if err != nil {
		t.Fatalf("CreateWorkPackage() error = %v", err)
	}
	if got["id"] != float64(99) || got["unknownResult"] != true {
		t.Fatalf("CreateWorkPackage() = %#v, want raw commit response", got)
	}
	if len(requests) != 3 {
		t.Fatalf("request count = %d, want bootstrap, validation, commit", len(requests))
	}
	if requests[0].method != http.MethodPost || requests[0].path != "/api/v3/projects/1/work_packages/form" || len(requests[0].body) != 0 {
		t.Fatalf("bootstrap request = %#v, want POST empty object", requests[0])
	}
	if requests[1].method != http.MethodPost || requests[1].path != "/api/v3/projects/1/work_packages/form" {
		t.Fatalf("validation request = %#v", requests[1])
	}
	if requests[1].body["subject"] != "from-json" || requests[1].body["serverField"] != "kept" {
		t.Fatalf("validation body = %#v, want overlay precedence and server field", requests[1].body)
	}
	links := requests[1].body["_links"].(map[string]any)
	for relation, href := range map[string]string{
		"self": "/api/v3/work_packages/1", "type": "/api/v3/types/2", "project": "/api/v3/projects/1", "status": "/api/v3/statuses/7",
	} {
		if links[relation].(map[string]any)["href"] != href {
			t.Fatalf("validation link %s = %#v, want %q", relation, links[relation], href)
		}
	}
	if !reflect.DeepEqual(requests[1].body["description"], map[string]any{"format": "markdown", "raw": "**details**"}) {
		t.Fatalf("description = %#v, want markdown shape", requests[1].body["description"])
	}
	if requests[2].method != http.MethodPost || requests[2].path != "/api/v3/custom/commit" {
		t.Fatalf("commit request = %#v, want dynamic POST", requests[2])
	}
}

func TestCreateWorkPackageDryRunDoesNotCommit(t *testing.T) {
	var calls int
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"_links":{}}}}`, r), nil
		}
		if calls == 2 {
			return endpointResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/should-not-call"}},"_embedded":{"validationErrors":{}}}`, r), nil
		}
		return endpointResponse(http.StatusInternalServerError, `{"message":"commit must not be called"}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	got, err := client.CreateWorkPackage(context.Background(), 1, 2, "subject", nil, nil, true)
	if err != nil || got["_type"] != "Form" {
		t.Fatalf("dry-run = %#v, %v; want validation form", got, err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want no commit", calls)
	}
}

func TestCreateWorkPackageTypedErrorsForValidationMissingPayloadAndCommit(t *testing.T) {
	tests := []struct {
		name       string
		bootstrap  string
		validation string
		want       any
		wantCalls  int
	}{
		{name: "missing bootstrap payload", bootstrap: `{"_embedded":{}}`, want: (*APIError)(nil), wantCalls: 1},
		{name: "validation errors", bootstrap: `{"_embedded":{"payload":{"_links":{}}}}`, validation: `{"_embedded":{"validationErrors":{"subject":{"message":"required"}}}}`, want: (*ValidationError)(nil), wantCalls: 2},
		{name: "missing commit", bootstrap: `{"_embedded":{"payload":{"_links":{}}}}`, validation: `{"_embedded":{"payload":{"subject":"subject"},"validationErrors":{}}}`, want: (*APIError)(nil), wantCalls: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return endpointResponse(http.StatusOK, tt.bootstrap, r), nil
				}
				return endpointResponse(http.StatusOK, tt.validation, r), nil
			})
			client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			_, err = client.CreateWorkPackage(context.Background(), 1, 2, "subject", nil, nil, false)
			if err == nil {
				t.Fatal("CreateWorkPackage() error = nil, want typed error")
			}
			switch tt.want.(type) {
			case *ValidationError:
				var validationErr *ValidationError
				if !errors.As(err, &validationErr) || !strings.Contains(validationErr.Error(), "validation") {
					t.Fatalf("error = %T (%v), want ValidationError", err, err)
				}
			default:
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("error = %T (%v), want APIError", err, err)
				}
			}
			if calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

func TestGetCreateWorkPackageFormPostsProvidedBody(t *testing.T) {
	var seen map[string]any
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &seen)
		return endpointResponse(http.StatusOK, `{"_type":"Form","unknown":"kept"}`, r), nil
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	got, err := client.GetCreateWorkPackageForm(context.Background(), 1, map[string]any{"subject": "draft"})
	if err != nil || got["unknown"] != "kept" {
		t.Fatalf("GetCreateWorkPackageForm() = %#v, %v", got, err)
	}
	if !reflect.DeepEqual(seen, map[string]any{"subject": "draft"}) {
		t.Fatalf("body = %#v, want provided form body", seen)
	}
}
