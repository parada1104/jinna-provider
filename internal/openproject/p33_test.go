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

func stringPointer(value string) *string { return &value }

func TestUpdateWorkPackageFormCommitFlowUsesLockStatusOverlayAndDynamicPatch(t *testing.T) {
	type request struct {
		method string
		path   string
		body   map[string]any
		raw    string
	}
	var requests []request
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body []byte
		var err error
		if r.Body != nil {
			body, err = io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
		}
		recorded := request{method: r.Method, path: r.URL.Path, raw: string(body)}
		if len(body) > 0 {
			if err := json.Unmarshal(body, &recorded.body); err != nil {
				return nil, err
			}
		}
		requests = append(requests, recorded)
		switch len(requests) {
		case 1:
			return endpointResponse(http.StatusOK, `{"id":5,"lockVersion":3,"currentOnly":true}`, r), nil
		case 2:
			return endpointResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/custom/work_packages/5","method":"patch"}},"_embedded":{"payload":{"lockVersion":3,"subject":"json-subject","description":{"format":"markdown","raw":"details"},"_links":{"status":{"href":"/api/v3/statuses/99"}},"serverOnly":"kept"},"validationErrors":{}},"unknownForm":true}`, r), nil
		case 3:
			return endpointResponse(http.StatusOK, `{"id":5,"lockVersion":4,"unknownResult":true}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected request"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	got, err := client.UpdateWorkPackage(
		context.Background(),
		5,
		stringPointer("flag-subject"),
		stringPointer("details"),
		7,
		"/api/v3/statuses/8",
		map[string]any{
			"subject":     "json-subject",
			"_links":      map[string]any{"status": map[string]any{"href": "/api/v3/statuses/99"}},
			"customField": map[string]any{"unknown": true},
		},
		false,
	)
	if err != nil {
		t.Fatalf("UpdateWorkPackage() error = %v", err)
	}
	if got["unknownResult"] != true {
		t.Fatalf("UpdateWorkPackage() = %#v, want raw PATCH response", got)
	}
	if len(requests) != 3 {
		t.Fatalf("request count = %d, want GET, form POST, PATCH", len(requests))
	}
	if requests[0].method != http.MethodGet || requests[0].path != "/api/v3/work_packages/5" || requests[0].raw != "" {
		t.Fatalf("GET request = %#v, want empty GET /api/v3/work_packages/5", requests[0])
	}
	if requests[1].method != http.MethodPost || requests[1].path != "/api/v3/work_packages/5/form" {
		t.Fatalf("form request = %#v", requests[1])
	}
	wantForm := map[string]any{
		"lockVersion": float64(3),
		"subject":     "json-subject",
		"description": map[string]any{"format": "markdown", "raw": "details"},
		"_links":      map[string]any{"status": map[string]any{"href": "/api/v3/statuses/99"}},
		"customField": map[string]any{"unknown": true},
	}
	if !reflect.DeepEqual(requests[1].body, wantForm) {
		t.Fatalf("form body = %#v, want %#v", requests[1].body, wantForm)
	}
	if requests[1].raw != `{"_links":{"status":{"href":"/api/v3/statuses/99"}},"customField":{"unknown":true},"description":{"format":"markdown","raw":"details"},"lockVersion":3,"subject":"json-subject"}` {
		t.Fatalf("form raw body = %s, want exact request body", requests[1].raw)
	}
	if requests[2].method != http.MethodPatch || requests[2].path != "/api/v3/custom/work_packages/5" {
		t.Fatalf("PATCH request = %#v, want dynamic PATCH link", requests[2])
	}
	wantPatch := map[string]any{
		"lockVersion": float64(3),
		"subject":     "json-subject",
		"description": map[string]any{"format": "markdown", "raw": "details"},
		"_links":      map[string]any{"status": map[string]any{"href": "/api/v3/statuses/99"}},
		"serverOnly":  "kept",
	}
	if !reflect.DeepEqual(requests[2].body, wantPatch) {
		t.Fatalf("PATCH body = %#v, want embedded payload %#v", requests[2].body, wantPatch)
	}
	if requests[2].raw != `{"_links":{"status":{"href":"/api/v3/statuses/99"}},"description":{"format":"markdown","raw":"details"},"lockVersion":3,"serverOnly":"kept","subject":"json-subject"}` {
		t.Fatalf("PATCH raw body = %s, want exact embedded payload", requests[2].raw)
	}
}

func TestUpdateWorkPackageStatusHrefPrecedesID(t *testing.T) {
	var formBody map[string]any
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return endpointResponse(http.StatusOK, `{"lockVersion":1}`, r), nil
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &formBody); err != nil {
			return nil, err
		}
		return endpointResponse(http.StatusOK, `{"_type":"Form","_embedded":{"validationErrors":{}}}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	if _, err := client.UpdateWorkPackage(context.Background(), 5, nil, nil, 7, "/api/v3/statuses/custom", nil, true); err != nil {
		t.Fatalf("UpdateWorkPackage() error = %v", err)
	}
	links := formBody["_links"].(map[string]any)
	status := links["status"].(map[string]any)
	if status["href"] != "/api/v3/statuses/custom" {
		t.Fatalf("status href = %#v, want explicit status href over id", status["href"])
	}
}

func TestUpdateWorkPackageDryRunSkipsPatch(t *testing.T) {
	var calls []string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch len(calls) {
		case 1:
			return endpointResponse(http.StatusOK, `{"lockVersion":1}`, r), nil
		case 2:
			return endpointResponse(http.StatusOK, `{"_type":"Form","_links":{"commit":{"href":"/api/v3/should-not-patch"}},"_embedded":{"payload":{"lockVersion":1},"validationErrors":{}}}`, r), nil
		default:
			return endpointResponse(http.StatusInternalServerError, `{"message":"PATCH must not be called"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	got, err := client.UpdateWorkPackage(context.Background(), 5, nil, nil, nil, "", nil, true)
	if err != nil || got["_type"] != "Form" {
		t.Fatalf("dry-run = %#v, %v; want validation form", got, err)
	}
	if !reflect.DeepEqual(calls, []string{"GET /api/v3/work_packages/5", "POST /api/v3/work_packages/5/form"}) {
		t.Fatalf("calls = %v, want GET then form POST", calls)
	}
}

func TestUpdateWorkPackageRequiresLockBeforeForm(t *testing.T) {
	var calls int
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return endpointResponse(http.StatusOK, `{"id":5,"subject":"missing lock"}`, r), nil
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	_, err = client.UpdateWorkPackage(context.Background(), 5, nil, nil, nil, "", nil, false)
	if err == nil || !strings.Contains(err.Error(), "lockVersion") {
		t.Fatalf("error = %v, want lockVersion error", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T, want *APIError", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want GET only", calls)
	}
}

func TestUpdateWorkPackageFormErrorsAndMissingCommitPayload(t *testing.T) {
	tests := []struct {
		name       string
		form       string
		wantString string
		wantType   any
	}{
		{
			name:       "validation errors",
			form:       `{"_embedded":{"validationErrors":{"subject":{"message":"required"}}}}`,
			wantString: "validation",
			wantType:   (*ValidationError)(nil),
		},
		{
			name:       "missing payload",
			form:       `{"_links":{"commit":{"href":"/api/v3/work_packages/5"}},"_embedded":{"validationErrors":{}}}`,
			wantString: "embedded payload",
			wantType:   (*APIError)(nil),
		},
		{
			name:       "missing commit",
			form:       `{"_embedded":{"payload":{"lockVersion":1},"validationErrors":{}}}`,
			wantString: "commit link",
			wantType:   (*APIError)(nil),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return endpointResponse(http.StatusOK, `{"lockVersion":1}`, r), nil
				}
				return endpointResponse(http.StatusOK, tt.form, r), nil
			})
			client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			_, err = client.UpdateWorkPackage(context.Background(), 5, stringPointer("subject"), nil, nil, "", nil, false)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.wantString)) {
				t.Fatalf("error = %v, want %q", err, tt.wantString)
			}
			switch tt.wantType.(type) {
			case *ValidationError:
				var validationErr *ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("error = %T, want ValidationError", err)
				}
			case *APIError:
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("error = %T, want APIError", err)
				}
			}
			if calls != 2 {
				t.Fatalf("calls = %d, want GET and form POST only", calls)
			}
		})
	}
}
