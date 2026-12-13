package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIv3ParityParseAndValidation(t *testing.T) {
	validCases := []struct {
		name string
		args []string
		want string
	}{
		{name: "wp comment", args: []string{"wp", "comment", "9", "--comment", "hello", "--notify", "false"}, want: "wp comment"},
		{name: "wp comment no notify", args: []string{"wp", "comment", "9", "--comment", "hello"}, want: "wp comment"},
		{name: "wp form-update", args: []string{"wp", "form-update", "9", "--merge-json", `{"subject":"x"}`, "--dry-run"}, want: "wp form-update"},
		{name: "wp relations show", args: []string{"wp", "relations", "show", "12"}, want: "wp relations show"},
		{name: "wp relations update", args: []string{"wp", "relations", "update", "12", "--type", "follows", "--description", "wait", "--lag", "2"}, want: "wp relations update"},
		{name: "wp relations add with options", args: []string{"wp", "relations", "add", "9", "--to", "10", "--type", "follows", "--description", "d", "--lag", "1"}, want: "wp relations add"},
		{name: "time form-create", args: []string{"time", "form-create", "--merge-json", `{"hours":"PT1H"}`, "--dry-run"}, want: "time form-create"},
		{name: "time form-update", args: []string{"time", "form-update", "5", "--merge-json", `{"hours":"PT2H"}`}, want: "time form-update"},
		{name: "time create hours", args: []string{"time", "create", "--hours", "PT1H", "--spent-on", "2026-04-01", "--project", "demo", "--work-package", "9", "--activity", "3", "--comment", "work", "--dry-run"}, want: "time create"},
		{name: "time create merge-json", args: []string{"time", "create", "--merge-json", `{"hours":"PT1H"}`}, want: "time create"},
		{name: "time update", args: []string{"time", "update", "5", "--hours", "PT2H", "--dry-run"}, want: "time update"},
		{name: "time delete", args: []string{"time", "delete", "5"}, want: "time delete"},
		{name: "time activities show", args: []string{"time", "activities", "show", "3"}, want: "time activities show"},
		{name: "time schema", args: []string{"time", "schema"}, want: "time schema"},
		{name: "projects list filters", args: []string{"projects", "list", "--filters", `[{"active":{"operator":"=","values":["t"]}}]`, "--page-size", "10", "--offset", "2"}, want: "projects list"},
		{name: "wp list global", args: []string{"wp", "list", "--filters", `[]`}, want: "wp list"},
		{name: "versions list global", args: []string{"versions", "list", "--filters", `[]`}, want: "versions list"},
		{name: "types list global", args: []string{"types", "list"}, want: "types list"},
		{name: "users list global", args: []string{"users", "list", "--page-size", "10", "--offset", "2", "--filters", `[]`}, want: "users list"},
		{name: "portfolios list", args: []string{"portfolios", "list", "--page-size", "10", "--offset", "2", "--filters", `[]`}, want: "portfolios list"},
		{name: "portfolios show string", args: []string{"portfolios", "show", "my-portfolio"}, want: "portfolios show"},
		{name: "programs list", args: []string{"programs", "list", "--page-size", "10", "--offset", "2", "--filters", `[]`}, want: "programs list"},
		{name: "programs show numeric", args: []string{"programs", "show", "42"}, want: "programs show"},
		{name: "labels list", args: []string{"labels", "list", "--page-size", "10", "--offset", "2", "--filters", `[]`}, want: "labels list"},
		{name: "labels show", args: []string{"labels", "show", "7"}, want: "labels show"},
		{name: "custom-fields show", args: []string{"custom-fields", "show", "8"}, want: "custom-fields show"},
		{name: "custom-fields items", args: []string{"custom-fields", "items", "8", "--parent", "1", "--depth", "2", "--filters", `[]`}, want: "custom-fields items"},
		{name: "custom-fields item-show", args: []string{"custom-fields", "item-show", "99"}, want: "custom-fields item-show"},
		{name: "custom-options show", args: []string{"custom-options", "show", "15"}, want: "custom-options show"},
	}

	for _, tt := range validCases {
		t.Run("valid/"+tt.name, func(t *testing.T) {
			cmd, err := Parse(tt.args)
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tt.args, err)
			}
			if cmd.Name != tt.want {
				t.Fatalf("Name = %q, want %q", cmd.Name, tt.want)
			}
		})
	}

	invalidCases := []struct {
		name string
		args []string
	}{
		{name: "wp comment missing id", args: []string{"wp", "comment", "--comment", "hi"}},
		{name: "wp comment bad id", args: []string{"wp", "comment", "abc", "--comment", "hi"}},
		{name: "wp comment missing comment", args: []string{"wp", "comment", "9"}},
		{name: "wp comment blank comment", args: []string{"wp", "comment", "9", "--comment", "   "}},
		{name: "wp comment bad notify", args: []string{"wp", "comment", "9", "--comment", "hi", "--notify", "maybe"}},
		{name: "wp form-update missing id", args: []string{"wp", "form-update"}},
		{name: "wp relations show bad id", args: []string{"wp", "relations", "show", "x"}},
		{name: "wp relations update empty", args: []string{"wp", "relations", "update", "12"}},
		{name: "wp relations update bad lag", args: []string{"wp", "relations", "update", "12", "--lag", "abc"}},
		{name: "wp relations add bad lag", args: []string{"wp", "relations", "add", "9", "--to", "10", "--type", "follows", "--lag", "abc"}},
		{name: "time form-update missing id", args: []string{"time", "form-update"}},
		{name: "time create empty", args: []string{"time", "create"}},
		{name: "time create bad wp", args: []string{"time", "create", "--hours", "PT1H", "--work-package", "abc"}},
		{name: "time create bad activity", args: []string{"time", "create", "--hours", "PT1H", "--activity", "abc"}},
		{name: "time update empty", args: []string{"time", "update", "5"}},
		{name: "time update missing id", args: []string{"time", "update", "--hours", "PT1H"}},
		{name: "time delete missing id", args: []string{"time", "delete"}},
		{name: "time activities bad subcommand", args: []string{"time", "activities", "list"}},
		{name: "time activities show bad id", args: []string{"time", "activities", "show", "abc"}},
		{name: "time schema extra arg", args: []string{"time", "schema", "extra"}},
		{name: "versions list project and filters", args: []string{"versions", "list", "--project", "alpha", "--filters", `[]`}},
		{name: "users list project and filters", args: []string{"users", "list", "--project", "alpha", "--filters", `[]`}},
		{name: "users list project and page-size", args: []string{"users", "list", "--project", "alpha", "--page-size", "10"}},
		{name: "users list project and offset", args: []string{"users", "list", "--project", "alpha", "--offset", "2"}},
		{name: "portfolios show missing id", args: []string{"portfolios", "show"}},
		{name: "programs show missing id", args: []string{"programs", "show"}},
		{name: "labels show bad id", args: []string{"labels", "show", "abc"}},
		{name: "custom-fields show bad id", args: []string{"custom-fields", "show", "abc"}},
		{name: "custom-fields items bad parent", args: []string{"custom-fields", "items", "8", "--parent", "abc"}},
		{name: "custom-fields items bad depth", args: []string{"custom-fields", "items", "8", "--depth", "abc"}},
		{name: "custom-fields item-show bad id", args: []string{"custom-fields", "item-show", "abc"}},
		{name: "custom-options show bad id", args: []string{"custom-options", "show", "abc"}},
		{name: "wp list empty project", args: []string{"wp", "list", "--project", ""}},
		{name: "wp list whitespace project", args: []string{"wp", "list", "--project", "   "}},
		{name: "types list empty project", args: []string{"types", "list", "--project", ""}},
		{name: "users list empty project", args: []string{"users", "list", "--project", ""}},
		{name: "versions list empty project", args: []string{"versions", "list", "--project", ""}},
		{name: "queries list empty project", args: []string{"queries", "list", "--project", ""}},
		{name: "queries default empty project", args: []string{"queries", "default", "--project", ""}},
		{name: "memberships list empty project", args: []string{"memberships", "list", "--project", ""}},
		{name: "time create empty project", args: []string{"time", "create", "--hours", "PT1H", "--project", ""}},
		{name: "time update empty project", args: []string{"time", "update", "12", "--project", "", "--dry-run"}},
		{name: "wp relations update empty type", args: []string{"wp", "relations", "update", "7", "--type", ""}},
		{name: "wp relations update whitespace type", args: []string{"wp", "relations", "update", "7", "--type", "   "}},
		{name: "wp relations add empty type", args: []string{"wp", "relations", "add", "7", "--to", "8", "--type", ""}},
		{name: "wp relations add whitespace type", args: []string{"wp", "relations", "add", "7", "--to", "8", "--type", "   "}},
		{name: "time create empty hours", args: []string{"time", "create", "--hours", ""}},
		{name: "time create whitespace hours", args: []string{"time", "create", "--hours", "   "}},
		{name: "time create empty spent-on", args: []string{"time", "create", "--hours", "PT1H", "--spent-on", ""}},
		{name: "time create whitespace spent-on", args: []string{"time", "create", "--hours", "PT1H", "--spent-on", "   "}},
		{name: "time update empty hours", args: []string{"time", "update", "12", "--hours", ""}},
		{name: "time update empty spent-on", args: []string{"time", "update", "12", "--spent-on", ""}},
		{name: "time update whitespace spent-on", args: []string{"time", "update", "12", "--spent-on", "   "}},
	}

	for _, tt := range invalidCases {
		t.Run("reject/"+tt.name, func(t *testing.T) {
			called := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			}))
			defer server.Close()
			t.Setenv("OPENPROJECT_BASE_URL", server.URL)
			t.Setenv("OPENPROJECT_API_TOKEN", "secret")

			var stdout, stderr bytes.Buffer
			code := Run(tt.args, &stdout, &stderr)
			if code != 2 {
				t.Fatalf("Run(%q) code = %d, want 2 (stderr=%q)", tt.args, code, stderr.String())
			}
			if called {
				t.Fatalf("Run(%q) made HTTP request on usage error", tt.args)
			}
		})
	}
}

func TestRunWorkPackageCommentAndFormUpdate(t *testing.T) {
	type capturedReq struct {
		method string
		path   string
		query  string
		body   map[string]any
	}
	var reqs []capturedReq

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &decoded)
		}
		reqs = append(reqs, capturedReq{
			method: r.Method,
			path:   r.URL.Path,
			query:  r.URL.RawQuery,
			body:   decoded,
		})
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/work_packages/9":
			_, _ = w.Write([]byte(`{"id":9,"lockVersion":5}`))
		case "/api/v3/work_packages/9/activities":
			_, _ = w.Write([]byte(`{"id":42,"comment":{"raw":"hello"}}`))
		case "/api/v3/work_packages/9/form":
			_, _ = w.Write([]byte(`{"_embedded":{"payload":{"subject":"x"},"validationErrors":{}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"wp", "comment", "9", "--comment", "hello", "--notify", "false"}, &stdout, &stderr); code != 0 {
		t.Fatalf("wp comment code = %d, stderr = %q", code, stderr.String())
	}
	if len(reqs) != 1 || reqs[0].method != http.MethodPost || reqs[0].path != "/api/v3/work_packages/9/activities" || reqs[0].query != "notify=false" {
		t.Fatalf("got %#v", reqs)
	}
	if commentObj, ok := reqs[0].body["comment"].(map[string]any); !ok || commentObj["raw"] != "hello" {
		t.Fatalf("body = %#v", reqs[0].body)
	}
	if stdout.String() != "Added comment activity id=42 to work package 9\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}

	reqs = nil
	stdout.Reset()
	if code := Run([]string{"wp", "form-update", "9"}, &stdout, &stderr); code != 0 {
		t.Fatalf("wp form-update code = %d, stderr = %q", code, stderr.String())
	}
	if len(reqs) != 2 ||
		reqs[0].method != http.MethodGet || reqs[0].path != "/api/v3/work_packages/9" ||
		reqs[1].method != http.MethodPost || reqs[1].path != "/api/v3/work_packages/9/form" ||
		reqs[1].body["lockVersion"] != float64(5) {
		t.Fatalf("wp form-update reqs = %#v", reqs)
	}
	if stdout.String() != "Update form validated. validationErrors=0\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}

	reqs = nil
	stdout.Reset()
	if code := Run([]string{"wp", "form-update", "9", "--merge-json", `{"lockVersion":0,"subject":"x"}`}, &stdout, &stderr); code != 0 {
		t.Fatalf("wp form-update explicit lockVersion code = %d, stderr = %q", code, stderr.String())
	}
	if len(reqs) != 1 ||
		reqs[0].method != http.MethodPost || reqs[0].path != "/api/v3/work_packages/9/form" ||
		reqs[0].body["lockVersion"] != float64(0) || reqs[0].body["subject"] != "x" {
		t.Fatalf("wp form-update explicit lockVersion reqs = %#v", reqs)
	}
	if stdout.String() != "Update form validated. validationErrors=0\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunTimeEntriesCRUDAndMetadata(t *testing.T) {
	var requests []string
	var serverURL string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(raw)))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/time_entries/form":
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			if len(body) == 0 {
				_, _ = w.Write([]byte(`{"_embedded":{"payload":{"hours":"","spentOn":""},"validationErrors":{}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"_links":{"commit":{"href":"` + serverURL + `/api/v3/time_entries","method":"post"}},"_embedded":{"payload":{"hours":"PT1H","spentOn":"2026-04-01"},"validationErrors":{}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/time_entries":
			_, _ = w.Write([]byte(`{"id":55,"hours":"PT1H","spentOn":"2026-04-01"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/time_entries/55/form":
			_, _ = w.Write([]byte(`{"_links":{"commit":{"href":"` + serverURL + `/api/v3/time_entries/55","method":"patch"}},"_embedded":{"payload":{"hours":"PT2H","spentOn":"2026-04-01"},"validationErrors":{}}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v3/time_entries/55":
			_, _ = w.Write([]byte(`{"id":55,"hours":"PT2H","spentOn":"2026-04-01"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v3/time_entries/55":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/time_entries/activities/3":
			_, _ = w.Write([]byte(`{"id":3,"name":"Development","default":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/time_entries/schema":
			_, _ = w.Write([]byte(`{"_type":"Schema"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	serverURL = server.URL
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	var stdout, stderr bytes.Buffer

	if code := Run([]string{"time", "form-create"}, &stdout, &stderr); code != 0 {
		t.Fatalf("form-create code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Create form validated. validationErrors=0\n" {
		t.Fatalf("form-create stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "form-update", "55"}, &stdout, &stderr); code != 0 {
		t.Fatalf("form-update code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Update form validated. validationErrors=0\n" {
		t.Fatalf("form-update stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "create", "--hours", "PT1H", "--spent-on", "2026-04-01", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time create dry-run code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Create form validated. validationErrors=0\n" {
		t.Fatalf("time create dry-run stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "create", "--hours", "PT1H", "--spent-on", "2026-04-01", "--project", "demo", "--work-package", "9", "--activity", "3", "--comment", "work"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time create code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Created time entry id=55 hours=PT1H spentOn=2026-04-01\n" {
		t.Fatalf("time create stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "update", "55", "--hours", "PT2H", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time update dry-run code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Update form validated. validationErrors=0\n" {
		t.Fatalf("time update dry-run stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "update", "55", "--hours", "PT2H"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time update code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Updated time entry id=55 hours=PT2H spentOn=2026-04-01\n" {
		t.Fatalf("time update stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "delete", "55"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time delete code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Deleted time entry id=55\n" {
		t.Fatalf("time delete stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "activities", "show", "3"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time activities show code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "name:\tDevelopment") || !strings.Contains(stdout.String(), "default:\ttrue") {
		t.Fatalf("time activities show stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"time", "schema"}, &stdout, &stderr); code != 0 {
		t.Fatalf("time schema code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "_type:\tSchema\n" {
		t.Fatalf("time schema stdout = %q", stdout.String())
	}
}

func TestRunRelationsShowUpdateAndAddOptions(t *testing.T) {
	var seenBodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		seenBodies = append(seenBodies, body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/relations/12":
			_, _ = w.Write([]byte(`{"id":12,"type":"follows","description":"after","lag":2}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v3/relations/12":
			_, _ = w.Write([]byte(`{"id":12,"type":"precedes"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/work_packages/9/relations":
			_, _ = w.Write([]byte(`{"id":13,"type":"follows"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"wp", "relations", "show", "12"}, &stdout, &stderr); code != 0 {
		t.Fatalf("relations show code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "id:\t12") || !strings.Contains(stdout.String(), "lag:\t2") {
		t.Fatalf("relations show stdout = %q", stdout.String())
	}

	stdout.Reset()
	if code := Run([]string{"wp", "relations", "update", "12", "--type", "precedes", "--lag", "3"}, &stdout, &stderr); code != 0 {
		t.Fatalf("relations update code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.String() != "Updated relation id=12 type=precedes\n" {
		t.Fatalf("relations update stdout = %q", stdout.String())
	}
	if seenBodies[1]["type"] != "precedes" || seenBodies[1]["lag"] != float64(3) {
		t.Fatalf("relations update body = %#v", seenBodies[1])
	}

	stdout.Reset()
	if code := Run([]string{"wp", "relations", "add", "9", "--to", "10", "--type", "follows", "--description", "d", "--lag", "1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("relations add with options code = %d, stderr = %q", code, stderr.String())
	}
	if seenBodies[2]["description"] != "d" || seenBodies[2]["lag"] != float64(1) {
		t.Fatalf("relations add body = %#v", seenBodies[2])
	}
}

func TestRunGlobalListingsAndV18Catalogs(t *testing.T) {
	var seenPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/projects":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":1,"identifier":"p","name":"P"}]}}`))
		case "/api/v3/work_packages":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":2,"subject":"Global WP","_links":{"status":{"title":"New"}}}]}}`))
		case "/api/v3/versions":
			_, _ = w.Write([]byte(`{"_embedded":{"elements":[{"id":3,"name":"v1","status":"open"}]}}`))
		case "/api/v3/types":
			_, _ = w.Write([]byte(`{"_embedded":{"elements":[{"id":4,"name":"Task"}]}}`))
		case "/api/v3/users":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":5,"name":"Ada","login":"ada","email":"ada@example.com","status":"active"}]}}`))
		case "/api/v3/portfolios":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":10,"identifier":"port","name":"Portfolio A"}]}}`))
		case "/api/v3/portfolios/port":
			_, _ = w.Write([]byte(`{"id":10,"identifier":"port","name":"Portfolio A","active":true}`))
		case "/api/v3/programs":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":20,"identifier":"prog","name":"Program A"}]}}`))
		case "/api/v3/programs/20":
			_, _ = w.Write([]byte(`{"id":20,"identifier":"prog","name":"Program A","active":true}`))
		case "/api/v3/labels":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":30,"name":"urgent"}]}}`))
		case "/api/v3/labels/30":
			_, _ = w.Write([]byte(`{"id":30,"name":"urgent"}`))
		case "/api/v3/custom_fields/40":
			_, _ = w.Write([]byte(`{"id":40,"name":"Region","fieldFormat":"hierarchy"}`))
		case "/api/v3/custom_fields/40/items":
			_, _ = w.Write([]byte(`{"total":1,"_embedded":{"elements":[{"id":41,"label":"EMEA","short":"EU"}]}}`))
		case "/api/v3/custom_field_items/41":
			_, _ = w.Write([]byte(`{"id":41,"label":"EMEA","short":"EU"}`))
		case "/api/v3/custom_options/50":
			_, _ = w.Write([]byte(`{"id":50,"value":"High"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	cases := []struct {
		args []string
		want string
	}{
		{args: []string{"projects", "list", "--filters", `[]`}, want: "Projects (total=1, showing 1):"},
		{args: []string{"wp", "list"}, want: "Work packages (total=1, showing 1):"},
		{args: []string{"versions", "list"}, want: "Versions (1):"},
		{args: []string{"types", "list"}, want: "Types (1):"},
		{args: []string{"users", "list"}, want: "Users (total=1, showing 1):"},
		{args: []string{"portfolios", "list"}, want: "Portfolios (total=1, showing 1):"},
		{args: []string{"portfolios", "show", "port"}, want: "identifier:\tport"},
		{args: []string{"programs", "list"}, want: "Programs (total=1, showing 1):"},
		{args: []string{"programs", "show", "20"}, want: "name:\tProgram A"},
		{args: []string{"labels", "list"}, want: "Labels (total=1, showing 1):"},
		{args: []string{"labels", "show", "30"}, want: "name:\turgent"},
		{args: []string{"custom-fields", "show", "40"}, want: "fieldFormat:\thierarchy"},
		{args: []string{"custom-fields", "items", "40", "--parent", "1", "--depth", "2"}, want: "Custom field items (total=1, showing 1):"},
		{args: []string{"custom-fields", "item-show", "41"}, want: "label:\tEMEA"},
		{args: []string{"custom-options", "show", "50"}, want: "value:\tHigh"},
	}

	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(tc.args, &stdout, &stderr); code != 0 {
			t.Fatalf("Run(%q) code = %d, stderr = %q", tc.args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("Run(%q) stdout = %q, want %q", tc.args, stdout.String(), tc.want)
		}
	}
}

func TestRunNoFiltersOmitsFiltersQueryParam(t *testing.T) {
	var seen []struct {
		args  []string
		path  string
		query string
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, struct {
			args  []string
			path  string
			query string
		}{path: r.URL.Path, query: r.URL.RawQuery})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"total":0,"_embedded":{"elements":[]}}`))
	}))
	defer server.Close()
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	cases := []struct {
		args      []string
		wantPath  string
		wantQuery string
	}{
		{args: []string{"projects", "list"}, wantPath: "/api/v3/projects", wantQuery: "offset=1&pageSize=100"},
		{args: []string{"versions", "list"}, wantPath: "/api/v3/versions"},
		{args: []string{"users", "list"}, wantPath: "/api/v3/users"},
		{args: []string{"time", "list"}, wantPath: "/api/v3/time_entries"},
		{args: []string{"wp", "list"}, wantPath: "/api/v3/work_packages"},
		{args: []string{"portfolios", "list"}, wantPath: "/api/v3/portfolios"},
		{args: []string{"programs", "list"}, wantPath: "/api/v3/programs"},
		{args: []string{"labels", "list"}, wantPath: "/api/v3/labels"},
		{args: []string{"custom-fields", "items", "12", "--depth", "0"}, wantPath: "/api/v3/custom_fields/12/items", wantQuery: "depth=0"},
	}

	for _, tc := range cases {
		seen = nil
		var stdout, stderr bytes.Buffer
		if code := Run(tc.args, &stdout, &stderr); code != 0 {
			t.Fatalf("Run(%q) code = %d, stderr = %q", tc.args, code, stderr.String())
		}
		if len(seen) != 1 {
			t.Fatalf("Run(%q) made %d requests, want 1", tc.args, len(seen))
		}
		if seen[0].path != tc.wantPath {
			t.Fatalf("Run(%q) path = %q, want %q", tc.args, seen[0].path, tc.wantPath)
		}
		if strings.Contains(seen[0].query, "filters=") {
			t.Fatalf("Run(%q) query = %q, must not contain filters", tc.args, seen[0].query)
		}
		if tc.wantQuery != "" && seen[0].query != tc.wantQuery {
			t.Fatalf("Run(%q) query = %q, want %q", tc.args, seen[0].query, tc.wantQuery)
		}
	}
}

func TestRunAllowsEmptyCommentAndDescription(t *testing.T) {
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/time_entries/form":
			_, _ = w.Write([]byte(`{"_links":{"commit":{"href":"` + serverURL + `/api/v3/time_entries","method":"post"}},"_embedded":{"payload":{"hours":"PT1H"},"validationErrors":{}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/time_entries":
			_, _ = w.Write([]byte(`{"id":1,"hours":"PT1H","spentOn":"2026-04-01"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/time_entries/1/form":
			_, _ = w.Write([]byte(`{"_links":{"commit":{"href":"` + serverURL + `/api/v3/time_entries/1","method":"patch"}},"_embedded":{"payload":{"hours":"PT1H"},"validationErrors":{}}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v3/time_entries/1":
			_, _ = w.Write([]byte(`{"id":1,"hours":"PT1H","spentOn":"2026-04-01"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v3/relations/7":
			_, _ = w.Write([]byte(`{"id":7,"type":"follows"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	serverURL = server.URL
	t.Setenv("OPENPROJECT_BASE_URL", server.URL)
	t.Setenv("OPENPROJECT_API_TOKEN", "secret")

	for _, args := range [][]string{
		{"time", "create", "--hours", "PT1H", "--comment", ""},
		{"time", "update", "1", "--comment", ""},
		{"wp", "relations", "update", "7", "--description", ""},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("Run(%q) code = %d, stderr = %q", args, code, stderr.String())
		}
	}
}
