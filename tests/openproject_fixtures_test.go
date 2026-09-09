package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/parada1104/jinna-provider/internal/config"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

func TestOpenProjectFixtureSchemas(t *testing.T) {
	objects := map[string]string{
		"hal user":         fixtureHALUser,
		"collection":       fixtureCollection,
		"work package":     fixtureWorkPackage,
		"api error":        fixtureAPIError,
		"validation error": fixtureValidationError,
		"create bootstrap": fixtureCreateFormBootstrap,
		"create validated": fixtureCreateFormValidated,
		"create commit":    fixtureCreateCommit,
		"update form":      fixtureUpdateForm,
		"update commit":    fixtureUpdateCommit,
	}
	for name, raw := range objects {
		var object map[string]any
		if err := json.Unmarshal([]byte(raw), &object); err != nil {
			t.Fatalf("%s fixture is not an object: %v", name, err)
		}
		if len(object) == 0 {
			t.Fatalf("%s fixture is empty", name)
		}
	}

	var user map[string]any
	mustDecodeFixture(t, fixtureHALUser, &user)
	if links, ok := user["_links"].(map[string]any); !ok || links["self"] == nil {
		t.Fatalf("HAL user links = %#v, want self link", user["_links"])
	}
	var collection map[string]any
	mustDecodeFixture(t, fixtureCollection, &collection)
	if collection["_embedded"].(map[string]any)["elements"] == nil || collection["unknownCollectionField"] != "kept" {
		t.Fatalf("collection schema = %#v, want elements and unknown field", collection)
	}
	var form map[string]any
	mustDecodeFixture(t, fixtureCreateFormValidated, &form)
	commit := form["_links"].(map[string]any)["commit"].(map[string]any)
	if commit["href"] != "/api/v3/custom/commit/work-package-99" || commit["method"] != "post" {
		t.Fatalf("dynamic create commit = %#v", commit)
	}
	var errorBody map[string]any
	mustDecodeFixture(t, fixtureAPIError, &errorBody)
	if errorBody["errorIdentifier"] != "urn:openproject-org:api:v3:errors:Fixture" {
		t.Fatalf("API error identifier = %#v", errorBody["errorIdentifier"])
	}
	if fixtureEmptyBody != "" {
		t.Fatal("204 fixture must have an empty body")
	}
}

func TestOpenProjectFixtureTransportAuthFiltersFormsAndEmpty204(t *testing.T) {
	for _, tt := range []struct {
		name      string
		auth      config.AuthMode
		authorize string
	}{
		{name: "basic", auth: config.AuthBasic, authorize: "Basic " + base64.StdEncoding.EncodeToString([]byte("apikey:fixture-token"))},
		{name: "bearer", auth: config.AuthBearer, authorize: "Bearer fixture-token"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var forms atomic.Int32
			var commitCalls atomic.Int32
			server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != tt.authorize {
					t.Errorf("Authorization = %q, want %q", got, tt.authorize)
				}
				w.Header().Set("Content-Type", "application/hal+json")
				switch r.URL.Path {
				case "/api/v3/users/me":
					writeFixture(t, w, fixtureHALUser)
				case "/api/v3/projects/demo/work_packages":
					if r.URL.Query().Get("pageSize") != "25" || r.URL.Query().Get("offset") != "2" || !strings.Contains(r.URL.Query().Get("filters"), "status") {
						t.Errorf("collection query = %q", r.URL.RawQuery)
					}
					writeFixture(t, w, fixtureCollection)
				case "/api/v3/projects/demo/work_packages/form":
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Errorf("form body: %v", err)
					}
					if forms.Add(1) == 1 {
						if len(body) != 0 {
							t.Errorf("bootstrap body = %#v, want {}", body)
						}
						writeFixture(t, w, fixtureCreateFormBootstrap)
						return
					}
					if body["subject"] != "Fixture subject" {
						t.Errorf("validated body = %#v, want subject", body)
					}
					writeFixture(t, w, fixtureCreateFormValidated)
				case "/api/v3/custom/commit/work-package-99":
					if r.Method != http.MethodPost {
						t.Errorf("commit method = %s, want POST", r.Method)
					}
					commitCalls.Add(1)
					writeFixture(t, w, fixtureCreateCommit)
				case "/api/v3/work_packages/42/watchers/4":
					if r.Method != http.MethodDelete {
						t.Errorf("204 method = %s, want DELETE", r.Method)
					}
					w.WriteHeader(http.StatusNoContent)
				case "/api/v3/revisions/999":
					w.WriteHeader(http.StatusNotFound)
					writeFixture(t, w, fixtureAPIError)
				default:
					http.NotFound(w, r)
				}
			})
			defer server.Close()
			client := fixtureClient(t, server.URL, tt.auth)
			ctx := context.TODO()

			user, err := client.GetMe(ctx)
			if err != nil || user["customRole"] != "kept" {
				t.Fatalf("GetMe() = %#v, %v", user, err)
			}
			filters := []map[string]any{{"status": map[string]any{"operator": "=", "values": []string{"open"}}}}
			collection, err := client.ListWorkPackages(ctx, "demo", filters, 25, 2)
			if err != nil || collection["unknownCollectionField"] != "kept" {
				t.Fatalf("ListWorkPackages() = %#v, %v", collection, err)
			}
			created, err := client.CreateWorkPackage(ctx, "demo", 2, "Fixture subject", nil, nil, false)
			if err != nil || created["id"] != float64(99) {
				t.Fatalf("CreateWorkPackage() = %#v, %v", created, err)
			}
			if forms.Load() != 2 || commitCalls.Load() != 1 {
				t.Fatalf("form calls = %d, commit calls = %d, want 2 and 1", forms.Load(), commitCalls.Load())
			}
			if got, err := client.RemoveWorkPackageWatcher(ctx, 42, 4); err != nil || len(got) != 0 {
				t.Fatalf("RemoveWorkPackageWatcher() = %#v, %v; want empty 204 object", got, err)
			}
			_, err = client.GetRevision(ctx, 999)
			var apiErr *openproject.APIError
			if !errors.As(err, &apiErr) || apiErr.ErrorIdentifier != "urn:openproject-org:api:v3:errors:Fixture" {
				t.Fatalf("GetRevision() error = %v (%T), want fixture identifier", err, err)
			}
		})
	}
}

func TestOpenProjectFixtureValidationAndDynamicUpdate(t *testing.T) {
	var formCalls atomic.Int32
	var patchCalls atomic.Int32
	server := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/hal+json")
		switch r.URL.Path {
		case "/api/v3/work_packages/42":
			if r.Method == http.MethodGet {
				writeFixture(t, w, fixtureWorkPackage)
				return
			}
		case "/api/v3/work_packages/42/form":
			if r.Method == http.MethodPost {
				formCalls.Add(1)
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("update form body: %v", err)
				}
				if body["subject"] == "invalid" {
					writeFixture(t, w, fixtureValidationError)
					return
				}
				if body["lockVersion"] != float64(4) {
					t.Errorf("lockVersion = %#v, want 4", body["lockVersion"])
				}
				writeFixture(t, w, fixtureUpdateForm)
				return
			}
		case "/api/v3/custom/commit/work-package-42":
			if r.Method == http.MethodPatch {
				patchCalls.Add(1)
				writeFixture(t, w, fixtureUpdateCommit)
				return
			}
		}
		http.NotFound(w, r)
	})
	defer server.Close()
	client := fixtureClient(t, server.URL, config.AuthBasic)
	ctx := context.Background()

	subject := "Updated fixture subject"
	updated, err := client.UpdateWorkPackage(ctx, 42, &subject, nil, nil, "", nil, false)
	if err != nil || updated["lockVersion"] != float64(5) {
		t.Fatalf("UpdateWorkPackage() = %#v, %v", updated, err)
	}
	if formCalls.Load() != 1 || patchCalls.Load() != 1 {
		t.Fatalf("update form calls = %d, patch calls = %d, want 1 and 1", formCalls.Load(), patchCalls.Load())
	}

	invalid := "invalid"
	_, err = client.UpdateWorkPackage(ctx, 42, &invalid, nil, nil, "", nil, false)
	var validationErr *openproject.ValidationError
	if !errors.As(err, &validationErr) || validationErr.ValidationErrors["subject"] == nil {
		t.Fatalf("validation error = %v (%T), want subject details", err, err)
	}
}

func TestFixtureClientClose(t *testing.T) {
	client := fixtureClient(t, "https://op.example.test", config.AuthBasic)
	client.Close()
}

func mustDecodeFixture(t *testing.T, raw string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), target); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
}

func writeFixture(t *testing.T, writer io.Writer, body string) {
	t.Helper()
	written, err := io.WriteString(writer, body)
	if err != nil {
		t.Errorf("write fixture: %v", err)
	} else if written != len(body) {
		t.Errorf("write fixture wrote %d bytes, want %d", written, len(body))
	}
}
