package openproject

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/parada1104/jinna-provider/internal/config"
)

func readJSONBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	if r.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	if len(raw) == 0 {
		return nil
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode JSON body %q: %v", string(raw), err)
	}
	return decoded
}

func boolPtr(v bool) *bool    { return &v }
func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

func TestCommentWorkPackage(t *testing.T) {
	ctx := context.Background()

	for _, tt := range []struct {
		name      string
		notify    *bool
		wantQuery string
	}{
		{name: "notify nil sends no query params", notify: nil, wantQuery: ""},
		{name: "notify true", notify: boolPtr(true), wantQuery: "notify=true"},
		{name: "notify false", notify: boolPtr(false), wantQuery: "notify=false"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var captured *http.Request
			var capturedBody map[string]any
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				captured = r.Clone(r.Context())
				capturedBody = readJSONBody(t, r)
				return endpointResponse(http.StatusCreated, `{"id":99,"_type":"Activity::Comment"}`, r), nil
			})
			client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)

			got, err := client.CommentWorkPackage(ctx, 42, "hello world", tt.notify)
			if err != nil {
				t.Fatalf("CommentWorkPackage() error = %v", err)
			}
			if got["id"] != float64(99) {
				t.Fatalf("got = %#v, want id=99", got)
			}
			if captured.Method != http.MethodPost || captured.URL.Path != "/api/v3/work_packages/42/activities" {
				t.Fatalf("request = %s %s, want POST /api/v3/work_packages/42/activities", captured.Method, captured.URL.Path)
			}
			if captured.URL.RawQuery != tt.wantQuery {
				t.Fatalf("query = %q, want %q", captured.URL.RawQuery, tt.wantQuery)
			}
			wantBody := map[string]any{"comment": map[string]any{"raw": "hello world"}}
			if !reflect.DeepEqual(capturedBody, wantBody) {
				t.Fatalf("body = %#v, want %#v", capturedBody, wantBody)
			}
		})
	}
}

func TestTimeEntryFormsAndMetadataEndpoints(t *testing.T) {
	ctx := context.Background()
	var requests []*http.Request
	var bodies []map[string]any

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		bodies = append(bodies, readJSONBody(t, r))
		switch r.URL.Path {
		case "/api/v3/time_entries/form":
			return endpointResponse(http.StatusOK, `{"_type":"Form","_embedded":{"payload":{"hours":"PT1H"}}}`, r), nil
		case "/api/v3/time_entries/15/form":
			return endpointResponse(http.StatusOK, `{"_type":"Form","_embedded":{"payload":{"hours":"PT2H"}}}`, r), nil
		case "/api/v3/time_entries/activities/7":
			return endpointResponse(http.StatusOK, `{"id":7,"name":"Development"}`, r), nil
		case "/api/v3/time_entries/schema":
			return endpointResponse(http.StatusOK, `{"_type":"Schema"}`, r), nil
		case "/api/v3/time_entries/15":
			if r.Method == http.MethodDelete {
				return endpointResponse(http.StatusNoContent, "", r), nil
			}
		}
		return endpointResponse(http.StatusNotFound, `{"message":"unexpected"}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	if _, err := client.GetCreateTimeEntryForm(ctx); err != nil {
		t.Fatalf("GetCreateTimeEntryForm(nil) error = %v", err)
	}
	if _, err := client.GetCreateTimeEntryForm(ctx, map[string]any{"hours": "PT3H"}); err != nil {
		t.Fatalf("GetCreateTimeEntryForm(body) error = %v", err)
	}
	if _, err := client.GetUpdateTimeEntryForm(ctx, 15); err != nil {
		t.Fatalf("GetUpdateTimeEntryForm(nil) error = %v", err)
	}
	if _, err := client.GetUpdateTimeEntryForm(ctx, 15, map[string]any{"hours": "PT4H"}); err != nil {
		t.Fatalf("GetUpdateTimeEntryForm(body) error = %v", err)
	}
	act, err := client.GetTimeEntryActivity(ctx, 7)
	if err != nil || act["name"] != "Development" {
		t.Fatalf("GetTimeEntryActivity() = %#v, %v", act, err)
	}
	schema, err := client.GetTimeEntrySchema(ctx)
	if err != nil || schema["_type"] != "Schema" {
		t.Fatalf("GetTimeEntrySchema() = %#v, %v", schema, err)
	}
	del, err := client.DeleteTimeEntry(ctx, 15)
	if err != nil || len(del) != 0 {
		t.Fatalf("DeleteTimeEntry() = %#v, %v", del, err)
	}

	if len(requests) != 7 {
		t.Fatalf("requests = %d, want 7", len(requests))
	}
	if requests[0].Method != http.MethodPost || requests[0].URL.Path != "/api/v3/time_entries/form" || !reflect.DeepEqual(bodies[0], map[string]any{}) {
		t.Fatalf("req[0] = %s %s %#v", requests[0].Method, requests[0].URL.Path, bodies[0])
	}
	if requests[1].Method != http.MethodPost || requests[1].URL.Path != "/api/v3/time_entries/form" || !reflect.DeepEqual(bodies[1], map[string]any{"hours": "PT3H"}) {
		t.Fatalf("req[1] = %s %s %#v", requests[1].Method, requests[1].URL.Path, bodies[1])
	}
	if requests[2].Method != http.MethodPost || requests[2].URL.Path != "/api/v3/time_entries/15/form" || !reflect.DeepEqual(bodies[2], map[string]any{}) {
		t.Fatalf("req[2] = %s %s %#v", requests[2].Method, requests[2].URL.Path, bodies[2])
	}
	if requests[3].Method != http.MethodPost || requests[3].URL.Path != "/api/v3/time_entries/15/form" || !reflect.DeepEqual(bodies[3], map[string]any{"hours": "PT4H"}) {
		t.Fatalf("req[3] = %s %s %#v", requests[3].Method, requests[3].URL.Path, bodies[3])
	}
	if requests[4].Method != http.MethodGet || requests[4].URL.Path != "/api/v3/time_entries/activities/7" {
		t.Fatalf("req[4] = %s %s", requests[4].Method, requests[4].URL.Path)
	}
	if requests[5].Method != http.MethodGet || requests[5].URL.Path != "/api/v3/time_entries/schema" {
		t.Fatalf("req[5] = %s %s", requests[5].Method, requests[5].URL.Path)
	}
	if requests[6].Method != http.MethodDelete || requests[6].URL.Path != "/api/v3/time_entries/15" {
		t.Fatalf("req[6] = %s %s", requests[6].Method, requests[6].URL.Path)
	}
}

func TestCreateTimeEntryFormValidatedFlow(t *testing.T) {
	ctx := context.Background()

	t.Run("commits through server commit link with canonical entity link", func(t *testing.T) {
		var calls []string
		var formBodies []map[string]any
		var commitBody map[string]any
		formCall := 0

		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			body := readJSONBody(t, r)
			switch r.URL.Path {
			case "/api/v3/time_entries/form":
				formCall++
				formBodies = append(formBodies, body)
				if formCall == 1 {
					return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"spentOn":"2026-01-01","_links":{"user":{"href":"/api/v3/users/1"}}}}}`, r), nil
				}
				return endpointResponse(http.StatusOK, `{
					"_links":{"commit":{"href":"/api/v3/time_entries"}},
					"_embedded":{
						"payload":{"hours":"PT2H","spentOn":"2026-04-17","customField1":"val"},
						"validationErrors":{}
					}
				}`, r), nil
			case "/api/v3/time_entries":
				commitBody = body
				return endpointResponse(http.StatusCreated, `{"id":101,"hours":"PT2H"}`, r), nil
			default:
				return endpointResponse(http.StatusNotFound, `{"message":"unexpected"}`, r), nil
			}
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		got, err := client.CreateTimeEntry(
			ctx,
			"PT2H",
			"2026-04-17",
			"demo",
			55,
			3,
			strPtr("logged work"),
			map[string]any{"customField1": "val"},
			false,
		)
		if err != nil {
			t.Fatalf("CreateTimeEntry() error = %v", err)
		}
		if got["id"] != float64(101) {
			t.Fatalf("got = %#v, want id=101", got)
		}
		wantCalls := []string{
			"POST /api/v3/time_entries/form",
			"POST /api/v3/time_entries/form",
			"POST /api/v3/time_entries",
		}
		if !reflect.DeepEqual(calls, wantCalls) {
			t.Fatalf("calls = %v, want %v", calls, wantCalls)
		}
		if !reflect.DeepEqual(formBodies[0], map[string]any{}) {
			t.Fatalf("bootstrap body = %#v, want {}", formBodies[0])
		}
		links := formBodies[1]["_links"].(map[string]any)
		if links["project"].(map[string]any)["href"] != "/api/v3/projects/demo" {
			t.Fatalf("project link = %#v", links["project"])
		}
		if links["entity"].(map[string]any)["href"] != "/api/v3/work_packages/55" {
			t.Fatalf("entity link = %#v", links["entity"])
		}
		if _, hasDeprecated := links["workPackage"]; hasDeprecated {
			t.Fatalf("unexpected deprecated workPackage link in %#v", links)
		}
		if links["activity"].(map[string]any)["href"] != "/api/v3/time_entries/activities/3" {
			t.Fatalf("activity link = %#v", links["activity"])
		}
		if links["user"].(map[string]any)["href"] != "/api/v3/users/1" {
			t.Fatalf("bootstrap user link not preserved: %#v", links)
		}
		if formBodies[1]["customField1"] != "val" {
			t.Fatalf("extraPayload not merged: %#v", formBodies[1])
		}
		if commitBody["hours"] != "PT2H" || commitBody["customField1"] != "val" {
			t.Fatalf("commitBody = %#v", commitBody)
		}
	})

	t.Run("dryRun returns validated form without committing", func(t *testing.T) {
		var calls []string
		formCall := 0
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			formCall++
			if formCall == 1 {
				return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"spentOn":"2026-01-01"}}}`, r), nil
			}
			return endpointResponse(http.StatusOK, `{"_links":{"commit":{"href":"/api/v3/time_entries"}},"_embedded":{"payload":{"hours":"PT1H"}}}`, r), nil
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		got, err := client.CreateTimeEntry(ctx, "PT1H", "", nil, nil, nil, nil, nil, true)
		if err != nil {
			t.Fatalf("CreateTimeEntry(dryRun) error = %v", err)
		}
		if got["_embedded"] == nil {
			t.Fatalf("got = %#v", got)
		}
		if len(calls) != 2 {
			t.Fatalf("calls = %v, want 2 form calls and no commit", calls)
		}
	})

	t.Run("validation errors return ValidationError and do not commit", func(t *testing.T) {
		formCall := 0
		committed := false
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/api/v3/time_entries" {
				committed = true
			}
			formCall++
			if formCall == 1 {
				return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"spentOn":"2026-01-01"}}}`, r), nil
			}
			return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"hours":"PT1H"},"validationErrors":{"hours":{"message":"invalid"}}}}`, r), nil
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		_, err = client.CreateTimeEntry(ctx, "bad", "", nil, nil, nil, nil, nil, false)
		var valErr *ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("err = %T (%v), want *ValidationError", err, err)
		}
		if committed {
			t.Fatal("commit endpoint was called despite validation errors")
		}
	})

	t.Run("missing commit link fails without guessing", func(t *testing.T) {
		formCall := 0
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			formCall++
			if formCall == 1 {
				return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"spentOn":"2026-01-01"}}}`, r), nil
			}
			return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{"hours":"PT1H"}}}`, r), nil
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		_, err = client.CreateTimeEntry(ctx, "PT1H", "", nil, nil, nil, nil, nil, false)
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("err = %T (%v), want *APIError", err, err)
		}
	})
}

func TestUpdateTimeEntryFormValidatedFlow(t *testing.T) {
	ctx := context.Background()

	t.Run("validates without lockVersion and patches commit href", func(t *testing.T) {
		var calls []string
		var formBody map[string]any
		var patchBody map[string]any

		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.Method+" "+r.URL.Path)
			body := readJSONBody(t, r)
			switch r.URL.Path {
			case "/api/v3/time_entries/88/form":
				formBody = body
				return endpointResponse(http.StatusOK, `{
					"_links":{"commit":{"href":"/api/v3/time_entries/88"}},
					"_embedded":{"payload":{"hours":"PT3H","comment":{"raw":"updated"}}}
				}`, r), nil
			case "/api/v3/time_entries/88":
				if r.Method == http.MethodPatch {
					patchBody = body
					return endpointResponse(http.StatusOK, `{"id":88,"hours":"PT3H"}`, r), nil
				}
			}
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected"}`, r), nil
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		got, err := client.UpdateTimeEntry(
			ctx,
			88,
			strPtr("PT3H"),
			strPtr("2026-04-18"),
			nil,
			77,
			9,
			strPtr("updated"),
			map[string]any{"extra": true},
			false,
		)
		if err != nil {
			t.Fatalf("UpdateTimeEntry() error = %v", err)
		}
		if got["id"] != float64(88) {
			t.Fatalf("got = %#v", got)
		}
		wantCalls := []string{
			"POST /api/v3/time_entries/88/form",
			"PATCH /api/v3/time_entries/88",
		}
		if !reflect.DeepEqual(calls, wantCalls) {
			t.Fatalf("calls = %v, want %v", calls, wantCalls)
		}
		if _, hasLock := formBody["lockVersion"]; hasLock {
			t.Fatalf("time entry update should not send lockVersion: %#v", formBody)
		}
		links := formBody["_links"].(map[string]any)
		if links["entity"].(map[string]any)["href"] != "/api/v3/work_packages/77" {
			t.Fatalf("entity link = %#v", links["entity"])
		}
		if links["activity"].(map[string]any)["href"] != "/api/v3/time_entries/activities/9" {
			t.Fatalf("activity link = %#v", links["activity"])
		}
		if _, hasProj := links["project"]; hasProj {
			t.Fatalf("unexpected project link when projectID is nil: %#v", links)
		}
		if formBody["extra"] != true {
			t.Fatalf("extraPayload not merged: %#v", formBody)
		}
		if patchBody["hours"] != "PT3H" {
			t.Fatalf("patchBody = %#v", patchBody)
		}
	})

	t.Run("dryRun and validation errors", func(t *testing.T) {
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return endpointResponse(http.StatusOK, `{"_links":{"commit":{"href":"/api/v3/time_entries/88"}},"_embedded":{"payload":{"hours":"PT3H"}}}`, r), nil
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		res, err := client.UpdateTimeEntry(ctx, 88, strPtr("PT3H"), nil, nil, nil, nil, nil, nil, true)
		if err != nil || res["_links"] == nil {
			t.Fatalf("dryRun = %#v, %v", res, err)
		}

		errTransport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return endpointResponse(http.StatusOK, `{"_embedded":{"payload":{},"validationErrors":{"hours":{"message":"bad"}}}}`, r), nil
		})
		errClient, err := NewClient(testConfig(config.AuthBasic), WithTransport(errTransport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(errClient.Close)

		_, err = errClient.UpdateTimeEntry(ctx, 88, strPtr("bad"), nil, nil, nil, nil, nil, nil, false)
		var valErr *ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("err = %T (%v), want *ValidationError", err, err)
		}
	})
}

func TestRelationsParity(t *testing.T) {
	ctx := context.Background()
	var requests []*http.Request
	var bodies []map[string]any

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		bodies = append(bodies, readJSONBody(t, r))
		return endpointResponse(http.StatusOK, `{"id":5,"type":"follows"}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	// Backwards compatible AddWorkPackageRelation without options
	if _, err := client.AddWorkPackageRelation(ctx, 10, 20, "relates"); err != nil {
		t.Fatalf("AddWorkPackageRelation(no opts) error = %v", err)
	}
	// With RelationOptions
	if _, err := client.AddWorkPackageRelation(ctx, 10, 20, "follows", RelationOptions{
		Description: strPtr("blocks release"),
		Lag:         intPtr(3),
	}); err != nil {
		t.Fatalf("AddWorkPackageRelation(with opts) error = %v", err)
	}
	// GetRelation
	if _, err := client.GetRelation(ctx, 5); err != nil {
		t.Fatalf("GetRelation() error = %v", err)
	}
	// UpdateRelation with partial fields
	if _, err := client.UpdateRelation(ctx, 5, nil, strPtr("updated desc"), intPtr(2)); err != nil {
		t.Fatalf("UpdateRelation() error = %v", err)
	}

	wantPlain := map[string]any{
		"type":   "relates",
		"_links": map[string]any{"to": map[string]any{"href": "/api/v3/work_packages/20"}},
	}
	if !reflect.DeepEqual(bodies[0], wantPlain) {
		t.Fatalf("AddWorkPackageRelation(no opts) body = %#v, want %#v", bodies[0], wantPlain)
	}
	wantOpts := map[string]any{
		"type":        "follows",
		"_links":      map[string]any{"to": map[string]any{"href": "/api/v3/work_packages/20"}},
		"description": "blocks release",
		"lag":         float64(3),
	}
	if !reflect.DeepEqual(bodies[1], wantOpts) {
		t.Fatalf("AddWorkPackageRelation(opts) body = %#v, want %#v", bodies[1], wantOpts)
	}
	if requests[2].Method != http.MethodGet || requests[2].URL.Path != "/api/v3/relations/5" {
		t.Fatalf("GetRelation req = %s %s", requests[2].Method, requests[2].URL.Path)
	}
	if requests[3].Method != http.MethodPatch || requests[3].URL.Path != "/api/v3/relations/5" {
		t.Fatalf("UpdateRelation req = %s %s", requests[3].Method, requests[3].URL.Path)
	}
	wantPatch := map[string]any{
		"description": "updated desc",
		"lag":         float64(2),
	}
	if !reflect.DeepEqual(bodies[3], wantPatch) {
		t.Fatalf("UpdateRelation body = %#v, want %#v", bodies[3], wantPatch)
	}
}

func TestGetUpdateWorkPackageForm(t *testing.T) {
	ctx := context.Background()

	t.Run("auto-fetches lockVersion when omitted, nil, or lockVersion is nil", func(t *testing.T) {
		cases := []struct {
			name      string
			call      func(c *Client) (map[string]any, error)
			wantBody  map[string]any
			checkOrig func(t *testing.T)
		}{
			{
				name: "no body",
				call: func(c *Client) (map[string]any, error) {
					return c.GetUpdateWorkPackageForm(ctx, 12)
				},
				wantBody: map[string]any{"lockVersion": float64(7)},
			},
			{
				name: "nil body",
				call: func(c *Client) (map[string]any, error) {
					return c.GetUpdateWorkPackageForm(ctx, 12, nil)
				},
				wantBody: map[string]any{"lockVersion": float64(7)},
			},
		}

		noLockBody := map[string]any{
			"subject": "new",
			"_links":  map[string]any{"status": map[string]any{"href": "/api/v3/statuses/2"}},
		}
		cases = append(cases, struct {
			name      string
			call      func(c *Client) (map[string]any, error)
			wantBody  map[string]any
			checkOrig func(t *testing.T)
		}{
			name: "body without lockVersion",
			call: func(c *Client) (map[string]any, error) {
				return c.GetUpdateWorkPackageForm(ctx, 12, noLockBody)
			},
			wantBody: map[string]any{
				"lockVersion": float64(7),
				"subject":     "new",
				"_links":      map[string]any{"status": map[string]any{"href": "/api/v3/statuses/2"}},
			},
			checkOrig: func(t *testing.T) {
				t.Helper()
				if _, exists := noLockBody["lockVersion"]; exists {
					t.Fatalf("caller map was mutated: %#v", noLockBody)
				}
			},
		})

		nilLockBody := map[string]any{
			"lockVersion": nil,
			"subject":     "with-nil-lock",
		}
		cases = append(cases, struct {
			name      string
			call      func(c *Client) (map[string]any, error)
			wantBody  map[string]any
			checkOrig func(t *testing.T)
		}{
			name: "body with nil lockVersion",
			call: func(c *Client) (map[string]any, error) {
				return c.GetUpdateWorkPackageForm(ctx, 12, nilLockBody)
			},
			wantBody: map[string]any{
				"lockVersion": float64(7),
				"subject":     "with-nil-lock",
			},
			checkOrig: func(t *testing.T) {
				t.Helper()
				v, exists := nilLockBody["lockVersion"]
				if !exists || v != nil {
					t.Fatalf("caller map with nil lockVersion was mutated: %#v", nilLockBody)
				}
			},
		})

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var paths []string
				var bodies []map[string]any
				transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					paths = append(paths, r.Method+" "+r.URL.Path)
					bodies = append(bodies, readJSONBody(t, r))
					if r.Method == http.MethodGet && r.URL.Path == "/api/v3/work_packages/12" {
						return endpointResponse(http.StatusOK, `{"id":12,"lockVersion":7}`, r), nil
					}
					return endpointResponse(http.StatusOK, `{"_type":"Form"}`, r), nil
				})
				client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(client.Close)

				if _, err := tc.call(client); err != nil {
					t.Fatalf("GetUpdateWorkPackageForm() error = %v", err)
				}
				wantPaths := []string{
					"GET /api/v3/work_packages/12",
					"POST /api/v3/work_packages/12/form",
				}
				if !reflect.DeepEqual(paths, wantPaths) {
					t.Fatalf("paths = %#v, want %#v", paths, wantPaths)
				}
				if !reflect.DeepEqual(bodies[1], tc.wantBody) {
					t.Fatalf("POST body = %#v, want %#v", bodies[1], tc.wantBody)
				}
				if tc.checkOrig != nil {
					tc.checkOrig(t)
				}
			})
		}
	})

	t.Run("preserves explicit non-nil lockVersion without prior GET", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			lockVersion any
			wantLock    float64
		}{
			{name: "positive lockVersion", lockVersion: 3, wantLock: 3},
			{name: "zero lockVersion", lockVersion: 0, wantLock: 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var paths []string
				var bodies []map[string]any
				transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					paths = append(paths, r.Method+" "+r.URL.Path)
					bodies = append(bodies, readJSONBody(t, r))
					return endpointResponse(http.StatusOK, `{"_type":"Form"}`, r), nil
				})
				client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(client.Close)

				callerBody := map[string]any{"lockVersion": tc.lockVersion, "subject": "explicit"}
				if _, err := client.GetUpdateWorkPackageForm(ctx, 12, callerBody); err != nil {
					t.Fatalf("GetUpdateWorkPackageForm() error = %v", err)
				}
				wantPaths := []string{"POST /api/v3/work_packages/12/form"}
				if !reflect.DeepEqual(paths, wantPaths) {
					t.Fatalf("paths = %#v, want %#v", paths, wantPaths)
				}
				wantBody := map[string]any{"lockVersion": tc.wantLock, "subject": "explicit"}
				if !reflect.DeepEqual(bodies[0], wantBody) {
					t.Fatalf("POST body = %#v, want %#v", bodies[0], wantBody)
				}
			})
		}
	})

	t.Run("returns error when GetWorkPackage fails", func(t *testing.T) {
		var paths []string
		transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			paths = append(paths, r.Method+" "+r.URL.Path)
			return endpointResponse(http.StatusNotFound, `{"_type":"Error","message":"Not found"}`, r), nil
		})
		client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)

		_, err = client.GetUpdateWorkPackageForm(ctx, 12)
		if err == nil {
			t.Fatal("expected error when GetWorkPackage fails")
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
			t.Fatalf("err = %v, want 404 APIError", err)
		}
		if !reflect.DeepEqual(paths, []string{"GET /api/v3/work_packages/12"}) {
			t.Fatalf("paths = %#v, want only GET", paths)
		}
	})

	t.Run("returns error when GetWorkPackage response lacks lockVersion", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			resp string
		}{
			{name: "missing key", resp: `{"id":12,"subject":"no lock"}`},
			{name: "null value", resp: `{"id":12,"lockVersion":null}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var paths []string
				transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					paths = append(paths, r.Method+" "+r.URL.Path)
					return endpointResponse(http.StatusOK, tc.resp, r), nil
				})
				client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(client.Close)

				_, err = client.GetUpdateWorkPackageForm(ctx, 12)
				if err == nil {
					t.Fatal("expected error when lockVersion is missing")
				}
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.Message != "Work package has no lockVersion" {
					t.Fatalf("err = %v, want APIError with 'Work package has no lockVersion'", err)
				}
				if !reflect.DeepEqual(paths, []string{"GET /api/v3/work_packages/12"}) {
					t.Fatalf("paths = %#v, want only GET", paths)
				}
			})
		}
	})
}

func TestGlobalSearchesAndV18Catalogs(t *testing.T) {
	ctx := context.Background()
	var requests []*http.Request

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[]}}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	sampleFilter := []map[string]any{{"status": map[string]any{"operator": "o", "values": []string{}}}}

	// Global searches
	if _, err := client.ListProjectsWithFilters(ctx, sampleFilter, 25, 2); err != nil {
		t.Fatalf("ListProjectsWithFilters: %v", err)
	}
	if _, err := client.ListWorkPackages(ctx, nil, nil); err != nil {
		t.Fatalf("ListWorkPackages(nil): %v", err)
	}
	if _, err := client.ListWorkPackages(ctx, "   ", nil); err != nil {
		t.Fatalf("ListWorkPackages(blank): %v", err)
	}
	if _, err := client.ListWorkPackages(ctx, "demo", nil); err != nil {
		t.Fatalf("ListWorkPackages(demo): %v", err)
	}
	if _, err := client.ListVersions(ctx, nil); err != nil {
		t.Fatalf("ListVersions(nil): %v", err)
	}
	if _, err := client.ListVersions(ctx, sampleFilter); err != nil {
		t.Fatalf("ListVersions(filters): %v", err)
	}
	if _, err := client.ListTypes(ctx); err != nil {
		t.Fatalf("ListTypes: %v", err)
	}
	if _, err := client.ListUsers(ctx, sampleFilter); err != nil {
		t.Fatalf("ListUsers: %v", err)
	}

	// v18 catalogs
	if _, err := client.ListPortfolios(ctx, sampleFilter); err != nil {
		t.Fatalf("ListPortfolios: %v", err)
	}
	if _, err := client.GetPortfolio(ctx, 1); err != nil {
		t.Fatalf("GetPortfolio: %v", err)
	}
	if _, err := client.ListPrograms(ctx, nil, 10, 3); err != nil {
		t.Fatalf("ListPrograms: %v", err)
	}
	if _, err := client.GetProgram(ctx, 2); err != nil {
		t.Fatalf("GetProgram: %v", err)
	}
	if _, err := client.ListLabels(ctx, nil); err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if _, err := client.GetLabel(ctx, 3); err != nil {
		t.Fatalf("GetLabel: %v", err)
	}
	if _, err := client.GetCustomField(ctx, 4); err != nil {
		t.Fatalf("GetCustomField: %v", err)
	}
	if _, err := client.ListCustomFieldItems(ctx, 4, nil, nil, nil); err != nil {
		t.Fatalf("ListCustomFieldItems(nil): %v", err)
	}
	if _, err := client.ListCustomFieldItems(ctx, 4, intPtr(10), intPtr(2), sampleFilter); err != nil {
		t.Fatalf("ListCustomFieldItems(params): %v", err)
	}
	if _, err := client.GetCustomFieldItem(ctx, 5); err != nil {
		t.Fatalf("GetCustomFieldItem: %v", err)
	}
	if _, err := client.GetCustomOption(ctx, 6); err != nil {
		t.Fatalf("GetCustomOption: %v", err)
	}

	wantPaths := []string{
		"/api/v3/projects",
		"/api/v3/work_packages",
		"/api/v3/work_packages",
		"/api/v3/projects/demo/work_packages",
		"/api/v3/versions",
		"/api/v3/versions",
		"/api/v3/types",
		"/api/v3/users",
		"/api/v3/portfolios",
		"/api/v3/portfolios/1",
		"/api/v3/programs",
		"/api/v3/programs/2",
		"/api/v3/labels",
		"/api/v3/labels/3",
		"/api/v3/custom_fields/4",
		"/api/v3/custom_fields/4/items",
		"/api/v3/custom_fields/4/items",
		"/api/v3/custom_field_items/5",
		"/api/v3/custom_options/6",
	}
	if len(requests) != len(wantPaths) {
		t.Fatalf("requests = %d, want %d", len(requests), len(wantPaths))
	}
	for i, req := range requests {
		if req.Method != http.MethodGet || req.URL.Path != wantPaths[i] {
			t.Errorf("req[%d] = %s %s, want GET %s", i, req.Method, req.URL.Path, wantPaths[i])
		}
	}

	// Check specific query expectations
	if q := requests[0].URL.Query(); q.Get("pageSize") != "25" || q.Get("offset") != "2" || q.Get("filters") == "" {
		t.Errorf("ListProjectsWithFilters query = %v", q)
	}
	if requests[4].URL.RawQuery != "" {
		t.Errorf("ListVersions(nil) query = %q, want empty", requests[4].URL.RawQuery)
	}
	if requests[5].URL.Query().Get("filters") == "" {
		t.Errorf("ListVersions(filters) missing filters query")
	}
	if q := requests[7].URL.Query(); q.Get("pageSize") != "100" || q.Get("offset") != "1" || q.Get("filters") == "" {
		t.Errorf("ListUsers query = %v", q)
	}
	if q := requests[8].URL.Query(); q.Get("pageSize") != "100" || q.Get("offset") != "1" || q.Get("filters") == "" {
		t.Errorf("ListPortfolios query = %v", q)
	}
	if q := requests[10].URL.Query(); q.Get("pageSize") != "10" || q.Get("offset") != "3" || q.Get("filters") != "" {
		t.Errorf("ListPrograms query = %v", q)
	}
	if requests[15].URL.RawQuery != "" {
		t.Errorf("ListCustomFieldItems(nil) query = %q, want empty", requests[15].URL.RawQuery)
	}
	if q := requests[16].URL.Query(); q.Get("parent") != "10" || q.Get("depth") != "2" || q.Get("filters") == "" {
		t.Errorf("ListCustomFieldItems(params) query = %v", q)
	}
}

func TestTypedNilFiltersOmittedAndEmptySlicePreserved(t *testing.T) {
	ctx := context.Background()
	var requests []*http.Request

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.Clone(r.Context()))
		return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[]}}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	var typedNil []any
	emptySlice := []any{}

	if _, err := client.ListProjectsWithFilters(ctx, typedNil); err != nil {
		t.Fatalf("ListProjectsWithFilters(typedNil): %v", err)
	}
	if _, err := client.ListProjectsWithFilters(ctx, emptySlice); err != nil {
		t.Fatalf("ListProjectsWithFilters(emptySlice): %v", err)
	}
	if _, err := client.ListVersions(ctx, typedNil); err != nil {
		t.Fatalf("ListVersions(typedNil): %v", err)
	}
	if _, err := client.ListVersions(ctx, emptySlice); err != nil {
		t.Fatalf("ListVersions(emptySlice): %v", err)
	}
	if _, err := client.ListUsers(ctx, typedNil); err != nil {
		t.Fatalf("ListUsers(typedNil): %v", err)
	}
	if _, err := client.ListUsers(ctx, emptySlice); err != nil {
		t.Fatalf("ListUsers(emptySlice): %v", err)
	}
	if _, err := client.ListCustomFieldItems(ctx, 4, nil, nil, typedNil); err != nil {
		t.Fatalf("ListCustomFieldItems(typedNil): %v", err)
	}
	if _, err := client.ListCustomFieldItems(ctx, 4, nil, nil, emptySlice); err != nil {
		t.Fatalf("ListCustomFieldItems(emptySlice): %v", err)
	}

	if len(requests) != 8 {
		t.Fatalf("requests = %d, want 8", len(requests))
	}
	for i := 0; i < 8; i += 2 {
		qNil := requests[i].URL.Query()
		if qNil.Has("filters") {
			t.Errorf("req[%d] (typedNil) unexpectedly has filters=%q", i, qNil.Get("filters"))
		}
		qEmpty := requests[i+1].URL.Query()
		if !qEmpty.Has("filters") || qEmpty.Get("filters") != "[]" {
			t.Errorf("req[%d] (emptySlice) filters = %q (has=%v), want \"[]\"", i+1, qEmpty.Get("filters"), qEmpty.Has("filters"))
		}
	}
}

func TestWriteRequestsDoNotReplayOn307Redirect(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name string
		call func(c *Client) error
	}{
		{
			name: "POST CommentWorkPackage",
			call: func(c *Client) error {
				_, err := c.CommentWorkPackage(ctx, 42, "hello", nil)
				return err
			},
		},
		{
			name: "POST AddWorkPackageRelation",
			call: func(c *Client) error {
				_, err := c.AddWorkPackageRelation(ctx, 10, 20, "relates")
				return err
			},
		},
		{
			name: "PATCH UpdateRelation",
			call: func(c *Client) error {
				_, err := c.UpdateRelation(ctx, 5, strPtr("follows"), nil, nil)
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var finalCalls atomic.Int32
			final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				finalCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":1}`)
			}))
			t.Cleanup(final.Close)

			var redirectCalls atomic.Int32
			redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				redirectCalls.Add(1)
				http.Redirect(w, r, final.URL+r.URL.Path, http.StatusTemporaryRedirect)
			}))
			t.Cleanup(redirect.Close)

			base, _ := url.Parse(redirect.URL)
			cfg := testConfig(config.AuthBasic)
			cfg.BaseURL = redirect.URL
			cfg.APIV3Root = redirect.URL + "/api/v3"
			cfg.WebOrigin = base.Scheme + "://" + base.Host

			client, err := NewClient(cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)

			err = tc.call(client)
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %T (%v), want *APIError", err, err)
			}
			if apiErr.StatusCode != http.StatusTemporaryRedirect {
				t.Fatalf("StatusCode = %d, want %d", apiErr.StatusCode, http.StatusTemporaryRedirect)
			}
			if redirectCalls.Load() != 1 {
				t.Fatalf("redirectCalls = %d, want 1", redirectCalls.Load())
			}
			if finalCalls.Load() != 0 {
				t.Fatalf("finalCalls = %d, want 0 (write request replayed across 307 redirect)", finalCalls.Load())
			}
		})
	}
}
