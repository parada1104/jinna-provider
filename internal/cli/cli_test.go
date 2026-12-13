package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCommandGroupsAndRequiredArguments(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		want  string
		check func(t *testing.T, command Command)
	}{
		{name: "health", args: []string{"health", "--json", "--env-file", "override.env"}, want: "health", check: func(t *testing.T, command Command) {
			if !command.JSON || command.EnvFile != "override.env" {
				t.Fatalf("common options = %#v", command)
			}
		}},
		{name: "whoami", args: []string{"whoami"}, want: "whoami"},
		{name: "projects", args: []string{"projects", "list", "--page-size", "20", "--offset", "3"}, want: "projects list"},
		{name: "statuses", args: []string{"statuses", "list"}, want: "statuses list"},
		{name: "types", args: []string{"types", "list", "--project", "alpha"}, want: "types list"},
		{name: "users", args: []string{"users", "list", "--project", "alpha"}, want: "users list"},
		{name: "queries list", args: []string{"queries", "list", "--project", "alpha", "--page-size", "2", "--offset", "4"}, want: "queries list"},
		{name: "queries show", args: []string{"queries", "show", "12"}, want: "queries show"},
		{name: "queries default", args: []string{"queries", "default"}, want: "queries default"},
		{name: "priorities", args: []string{"priorities", "list"}, want: "priorities list"},
		{name: "categories", args: []string{"categories", "list", "--project", "alpha"}, want: "categories list"},
		{name: "versions", args: []string{"versions", "list", "--project", "alpha"}, want: "versions list"},
		{name: "time list", args: []string{"time", "list", "--filters", "[]"}, want: "time list"},
		{name: "time show", args: []string{"time", "show", "17"}, want: "time show"},
		{name: "memberships", args: []string{"memberships", "list", "--project", "alpha"}, want: "memberships list"},
		{name: "revision", args: []string{"revisions", "show", "9"}, want: "revisions show"},
		{name: "wp list", args: []string{"wp", "list", "--project", "alpha", "--filters", "[]"}, want: "wp list"},
		{name: "wp show", args: []string{"wp", "show", "9"}, want: "wp show"},
		{name: "wp activities", args: []string{"wp", "activities", "9"}, want: "wp activities"},
		{name: "wp available projects", args: []string{"wp", "available-projects", "9"}, want: "wp available-projects"},
		{name: "wp relation candidates", args: []string{"wp", "relation-candidates", "9"}, want: "wp relation-candidates"},
		{name: "wp available watchers", args: []string{"wp", "available-watchers", "9"}, want: "wp available-watchers"},
		{name: "wp revisions", args: []string{"wp", "revisions", "9"}, want: "wp revisions"},
		{name: "watchers list", args: []string{"wp", "watchers", "list", "9"}, want: "wp watchers list"},
		{name: "watchers add", args: []string{"wp", "watchers", "add", "9", "--user", "4"}, want: "wp watchers add"},
		{name: "watchers remove", args: []string{"wp", "watchers", "remove", "9", "--user", "4"}, want: "wp watchers remove"},
		{name: "relations list", args: []string{"wp", "relations", "list", "9"}, want: "wp relations list"},
		{name: "relations add", args: []string{"wp", "relations", "add", "9", "--to", "10", "--type", "blocks"}, want: "wp relations add"},
		{name: "relations remove", args: []string{"wp", "relations", "remove", "--relation", "11"}, want: "wp relations remove"},
		{name: "form dump", args: []string{"wp", "form-dump-create", "--project", "alpha", "--merge-json", `{"priority":2}`, "--dry-run"}, want: "wp form-dump-create"},
		{name: "create", args: []string{"wp", "create", "--project", "alpha", "--type-id", "2", "--subject", "New", "--description", "body", "--merge-json", `{"x":true}`, "--dry-run"}, want: "wp create"},
		{name: "update", args: []string{"wp", "update", "9", "--status-id", "3", "--merge-json", `{"x":true}`}, want: "wp update"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, err := Parse(tt.args)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if command.Name != tt.want {
				t.Fatalf("Name = %q, want %q", command.Name, tt.want)
			}
			if tt.check != nil {
				tt.check(t, command)
			}
		})
	}

	for _, tt := range []struct {
		name string
		args []string
	}{
		{name: "missing group", args: nil},
		{name: "missing project", args: []string{"categories", "list"}},
		{name: "missing id", args: []string{"wp", "show"}},
		{name: "bad id", args: []string{"queries", "show", "not-a-number"}},
		{name: "retired markdown renderer", args: []string{"render", "markdown", "--text", "**hello**"}},
		{name: "empty update", args: []string{"wp", "update", "9"}},
	} {
		t.Run("reject "+tt.name, func(t *testing.T) {
			if _, err := Parse(tt.args); err == nil {
				t.Fatal("Parse() error = nil, want usage error")
			}
		})
	}
}

func TestLeafHelpSkipsRequiredArgumentsAndConfiguration(t *testing.T) {
	command, err := Parse([]string{"wp", "create", "--help"})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !command.Help || command.Name != "wp create" {
		t.Fatalf("command = %#v", command)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"wp", "create", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Usage: jinna wp create") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestParseRejectsMalformedFiltersAndMergeJSON(t *testing.T) {
	for _, args := range [][]string{
		{"time", "list", "--filters", `{"status_id":1}`},
		{"wp", "list", "--project", "alpha", "--filters", `"wrong"`},
		{"wp", "create", "--project", "alpha", "--type-id", "2", "--subject", "x", "--merge-json", `[]`},
		{"wp", "update", "9", "--subject", "x", "--merge-json", `@does-not-exist.json`},
	} {
		if _, err := Parse(args); err == nil {
			t.Fatalf("Parse(%q) error = nil, want error", args)
		}
	}
}

func TestRunLoadsExplicitEnvFileWithPrecedenceAndDispatchesHealth(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v3/users/me" {
			t.Errorf("path = %q", request.URL.Path)
		}
		gotAuth = request.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"name":"Ada","unknown":"retained"}`))
	}))
	defer server.Close()

	t.Setenv("OPENPROJECT_BASE_URL", "https://inherited.example")
	t.Setenv("OPENPROJECT_API_TOKEN", "inherited-token")
	t.Setenv("OPENPROJECT_AUTH", "basic")
	envFile := filepath.Join(t.TempDir(), "override.env")
	if err := os.WriteFile(envFile, []byte("OPENPROJECT_BASE_URL="+server.URL+"\nOPENPROJECT_API_TOKEN=explicit-token\nOPENPROJECT_AUTH=bearer\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{"health", "--json", "--env-file", envFile}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %q", code, stderr.String())
	}
	if gotAuth != "Bearer explicit-token" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	var response map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		t.Fatalf("stdout JSON: %v (%q)", err, stdout.String())
	}
	if response["unknown"] != "retained" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunUsageErrorDoesNotMakeRequest(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) { called = true }))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"wp", "list", "--project", "p", "--filters", `{"not":"array"}`}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("Run() code = %d, want 2", code)
	}
	if called {
		t.Fatal("usage error made an HTTP request")
	}
	if strings.Contains(stderr.String(), "secret") {
		t.Fatalf("stderr leaked token: %q", stderr.String())
	}
}

func TestRunRejectsRetiredMarkdownRendererWithoutRequest(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) { called = true }))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"render", "markdown", "--text", "**hello**"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("Run() code = %d, want 2", code)
	}
	if called {
		t.Fatal("retired command made an HTTP request")
	}
	if stdout.Len() != 0 || stderr.String() != "usage error: unknown command \"render\"\n" {
		t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestRunHumanOutputRendersCollectionsAndSingleResources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/api/v3/projects":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":7,"identifier":"demo","name":"Demo"}]}}`))
		case "/api/v3/work_packages/9":
			_, _ = w.Write([]byte(`{"id":9,"subject":"Fix bug","lockVersion":3,"_links":{"status":{"title":"New"}},"unknown":"kept"}`))
		default:
			http.NotFound(w, request)
		}
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"projects", "list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("projects list code = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "Projects (total=1, showing 1):") || !strings.Contains(got, "  7\tdemo\tDemo") {
		t.Fatalf("projects output = %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("projects stderr = %q", stderr.String())
	}

	stdout.Reset()
	if code := Run([]string{"wp", "show", "9"}, &stdout, &stderr); code != 0 {
		t.Fatalf("wp show code = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "id:\t9") || !strings.Contains(got, "subject:\tFix bug") || !strings.Contains(got, "status:\tNew") {
		t.Fatalf("wp show output = %q", got)
	}
}

func TestRunJSONPreservesRawObjectAndEmpty204(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/v3/work_packages/9" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":9,"unknown":{"nested":true}}`))
			return
		}
		if request.URL.Path == "/api/v3/work_packages/9/watchers/4" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, request)
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"wp", "show", "9", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("JSON show code = %d, stderr = %q", code, stderr.String())
	}
	if strings.HasPrefix(stdout.String(), "id:") || !strings.Contains(stdout.String(), `"unknown"`) {
		t.Fatalf("JSON output = %q", stdout.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("JSON output: %v (%q)", err, stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"wp", "watchers", "remove", "9", "--user", "4", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("JSON 204 code = %d, stderr = %q", code, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != "{}" {
		t.Fatalf("JSON 204 output = %q, want {}", got)
	}
}

func TestRunErrorsUseStderrExitCodesAndRedaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad secret-token","errorIdentifier":"auth"}`))
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret-token")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"health"}, &stdout, &stderr); code != 1 {
		t.Fatalf("API code = %d, want 1", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "API error:") || strings.Contains(stderr.String(), "secret-token") {
		t.Fatalf("API output = stdout %q stderr %q", stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	t.Setenv("OPENPROJECT_BASE_URL", "")
	t.Setenv("OPENPROJECT_API_TOKEN", "secret-token")
	if code := Run([]string{"health"}, &stdout, &stderr); code != 2 {
		t.Fatalf("config code = %d, want 2", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "configuration error") || strings.Contains(stderr.String(), "secret-token") {
		t.Fatalf("config output = stdout %q stderr %q", stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	t.Setenv("OPENPROJECT_BASE_URL", "http://127.0.0.1:1")
	if code := Run([]string{"health"}, &stdout, &stderr); code != 1 {
		t.Fatalf("network code = %d, want 1", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "Network error:") {
		t.Fatalf("network output = stdout %q stderr %q", stdout.String(), stderr.String())
	}
}

func TestRunDryRunRendersValidationSummaryWithoutCommit(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		switch calls {
		case 1:
			_, _ = w.Write([]byte(`{"_embedded":{"payload":{"subject":"initial"}}}`))
		case 2:
			_, _ = w.Write([]byte(`{"_embedded":{"payload":{"subject":"validated"},"validationErrors":{}}}`))
		default:
			t.Error("dry-run issued an unexpected commit request")
			http.Error(w, "unexpected commit", http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"wp", "create", "--project", "demo", "--type-id", "2", "--subject", "New", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("dry-run code = %d, stderr = %q", code, stderr.String())
	}
	if calls != 2 || stdout.String() != "Create form validated. validationErrors=0\n" {
		t.Fatalf("dry-run calls=%d stdout=%q", calls, stdout.String())
	}
}
