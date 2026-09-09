package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

type compatibilityMatrix struct {
	SchemaVersion int `json:"schemaVersion"`
	Reference     struct {
		Client string `json:"client"`
		Flows  string `json:"flows"`
		Venv   string `json:"venv"`
	} `json:"reference"`
	Inventory []compatibilityOperation `json:"inventory"`
	Flows     []compatibilityFlow      `json:"flows"`
	VenvCases []compatibilityVenvCase  `json:"venvCases"`
}

type compatibilityOperation struct {
	PythonMethod  string   `json:"pythonMethod"`
	Kind          string   `json:"kind"`
	ClientTests   []string `json:"clientTests"`
	BoundaryTests []string `json:"boundaryTests"`
}

type compatibilityFlow struct {
	PythonTest string   `json:"pythonTest"`
	GoTests    []string `json:"goTests"`
}

type compatibilityVenvCase struct {
	PythonTest  string `json:"pythonTest"`
	Status      string `json:"status"`
	Replacement string `json:"replacement"`
}

var goTestNamePattern = regexp.MustCompile(`(?m)^func\s+(Test[A-Za-z0-9_]+)\s*\(`)

func TestCompatibilityMatrixCoversPythonInventoryAndFlows(t *testing.T) {
	matrix := loadCompatibilityMatrix(t)
	if matrix.SchemaVersion != 1 {
		t.Fatalf("schemaVersion = %d, want 1", matrix.SchemaVersion)
	}
	if matrix.Reference.Client != "openproject_pm_client/client.py" || matrix.Reference.Flows != "tests/test_client_flows.py" || matrix.Reference.Venv != "tests/test_venv_utils.py" {
		t.Fatalf("reference inventory paths = %#v", matrix.Reference)
	}

	wantMethods := []string{
		"close", "resolve_href", "request_json", "get_me", "list_projects", "list_statuses",
		"list_types_for_project", "list_available_assignees_for_workspace", "list_available_assignees_for_project",
		"list_available_assignees", "list_work_packages", "get_work_package", "list_queries", "get_query",
		"get_default_query", "list_priorities", "list_categories_for_project", "list_versions_for_project",
		"list_work_package_activities", "list_work_package_available_projects", "list_work_package_available_relation_candidates",
		"list_work_package_available_watchers", "list_work_package_revisions", "get_revision", "list_work_package_watchers",
		"add_work_package_watcher", "remove_work_package_watcher", "list_work_package_relations", "add_work_package_relation",
		"remove_relation", "list_time_entries", "get_time_entry", "list_memberships", "render_markdown",
		"get_create_work_package_form", "create_work_package", "update_work_package",
	}
	if len(matrix.Inventory) != len(wantMethods) {
		t.Fatalf("inventory rows = %d, want %d", len(matrix.Inventory), len(wantMethods))
	}

	testNames := discoverGoTestNames(t)
	seenMethods := make(map[string]bool, len(matrix.Inventory))
	for _, operation := range matrix.Inventory {
		if seenMethods[operation.PythonMethod] {
			t.Errorf("duplicate inventory row for %q", operation.PythonMethod)
		}
		seenMethods[operation.PythonMethod] = true
		if !contains(wantMethods, operation.PythonMethod) {
			t.Errorf("unexpected inventoried Python method %q", operation.PythonMethod)
		}
		if operation.Kind == "" || len(operation.ClientTests) == 0 {
			t.Errorf("operation %q has no kind or client test mapping", operation.PythonMethod)
		}
		for _, testName := range append(operation.ClientTests, operation.BoundaryTests...) {
			if !testNames[testName] {
				t.Errorf("operation %q maps to missing Go test %q", operation.PythonMethod, testName)
			}
		}
		if operation.Kind == "endpoint" && len(operation.BoundaryTests) == 0 {
			t.Errorf("endpoint %q has no CLI or MCP test mapping", operation.PythonMethod)
		}
	}
	for _, method := range wantMethods {
		if !seenMethods[method] {
			t.Errorf("inventoried Python operation %q lacks a matrix row", method)
		}
	}

	wantFlows := []string{
		"test_resolve_href", "test_create_work_package_form_commit_flow", "test_update_work_package_patch_flow",
		"test_list_available_assignees_for_project", "test_api_error_message", "test_create_work_package_merge_json_overrides_and_links",
		"test_update_work_package_dry_run_returns_form", "test_available_assignees_workspace_then_project_fallback",
		"test_queries_and_lookup_endpoints", "test_work_package_collaboration_endpoints", "test_time_memberships_render_endpoints",
		"test_work_package_availability_and_revisions_endpoints", "test_revision_not_found_raises_api_error",
	}
	if len(matrix.Flows) != len(wantFlows) {
		t.Fatalf("flow rows = %d, want %d", len(matrix.Flows), len(wantFlows))
	}
	seenFlows := make(map[string]bool, len(matrix.Flows))
	for _, flow := range matrix.Flows {
		if seenFlows[flow.PythonTest] {
			t.Errorf("duplicate flow row for %q", flow.PythonTest)
		}
		seenFlows[flow.PythonTest] = true
		if !contains(wantFlows, flow.PythonTest) {
			t.Errorf("unexpected Python flow %q", flow.PythonTest)
		}
		if len(flow.GoTests) == 0 {
			t.Errorf("Python flow %q has no Go test mapping", flow.PythonTest)
		}
		for _, testName := range flow.GoTests {
			if !testNames[testName] {
				t.Errorf("Python flow %q maps to missing Go test %q", flow.PythonTest, testName)
			}
		}
	}
	for _, flow := range wantFlows {
		if !seenFlows[flow] {
			t.Errorf("Python flow %q lacks a matrix row", flow)
		}
	}

	if len(matrix.VenvCases) != 3 {
		t.Fatalf("venv rows = %d, want 3", len(matrix.VenvCases))
	}
	for _, testCase := range matrix.VenvCases {
		if testCase.Status != "obsolete-replaced" || !strings.Contains(testCase.Replacement, "binary smoke") {
			t.Errorf("venv case %q = %#v; want explicit obsolete replacement by binary smoke", testCase.PythonTest, testCase)
		}
	}

	if reference := os.Getenv("JINNA_PYTHON_REFERENCE"); reference != "" {
		assertPythonInventoryMatchesMatrix(t, reference, matrix)
	}
}

func loadCompatibilityMatrix(t *testing.T) compatibilityMatrix {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testSourceDir(t), "compatibility_matrix.json"))
	if err != nil {
		t.Fatalf("read compatibility matrix: %v", err)
	}
	var matrix compatibilityMatrix
	if err := json.Unmarshal(data, &matrix); err != nil {
		t.Fatalf("decode compatibility matrix: %v", err)
	}
	return matrix
}

func discoverGoTestNames(t *testing.T) map[string]bool {
	t.Helper()
	names := map[string]bool{}
	root := filepath.Dir(testSourceDir(t))
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && (info.Name() == ".git" || info.Name() == "vendor") {
			return filepath.SkipDir
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for _, match := range goTestNamePattern.FindAllStringSubmatch(string(data), -1) {
			names[match[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("discover Go test names: %v", err)
	}
	return names
}

func assertPythonInventoryMatchesMatrix(t *testing.T, reference string, matrix compatibilityMatrix) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(reference, "openproject_pm_client", "client.py"))
	if err != nil {
		t.Fatalf("read Python reference inventory: %v", err)
	}
	pattern := regexp.MustCompile(`(?m)^    def ([A-Za-z_]\w*)\(`)
	var methods []string
	for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
		if !strings.HasPrefix(match[1], "_") {
			methods = append(methods, match[1])
		}
	}
	var matrixMethods []string
	for _, operation := range matrix.Inventory {
		matrixMethods = append(matrixMethods, operation.PythonMethod)
	}
	sort.Strings(methods)
	sort.Strings(matrixMethods)
	if strings.Join(methods, "\x00") != strings.Join(matrixMethods, "\x00") {
		t.Fatalf("Python reference methods differ from matrix: reference=%v matrix=%v", methods, matrixMethods)
	}
}

func testSourceDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtimeCaller()
	if !ok {
		t.Fatal("locate compatibility matrix test source")
	}
	return filepath.Dir(file)
}

var runtimeCaller = func() (uintptr, string, int, bool) {
	return caller(0)
}

// caller is kept behind a variable so testSourceDir remains easy to replace in
// alternate runners that execute package tests from a copied source tree.
func caller(skip int) (uintptr, string, int, bool) {
	return runtime.Caller(skip + 1)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
