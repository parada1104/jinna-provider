package openproject

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAPIErrorBoundsStructuredDetailsAndPreservesIdentity(t *testing.T) {
	const token = "api-bound-secret"
	deep := any(token)
	for i := 0; i < 20; i++ {
		deep = map[string]any{"next": deep}
	}
	body := map[string]any{
		"message":         "request failed " + token,
		"errorIdentifier": "urn:error:" + token,
		"nested":          deep,
		"large":           strings.Repeat("x", maxDiagnosticBody*2),
	}

	apiErr := newAPIError(413, "fallback", body, strings.Repeat("raw "+token+" ", maxDiagnosticBody), token)
	if apiErr.StatusCode != 413 {
		t.Fatalf("status code = %d, want 413", apiErr.StatusCode)
	}
	if apiErr.Message != "request failed [REDACTED]" {
		t.Fatalf("message = %q, want redacted message", apiErr.Message)
	}
	if apiErr.ErrorIdentifier != "urn:error:[REDACTED]" {
		t.Fatalf("error identifier = %q, want redacted identifier", apiErr.ErrorIdentifier)
	}
	encoded, err := json.Marshal(apiErr.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) > maxDiagnosticBody {
		t.Fatalf("structured body size = %d, want <= %d", len(encoded), maxDiagnosticBody)
	}
	if got := diagnosticJSONDepth(apiErr.Body); got > 8 {
		t.Fatalf("structured body depth = %d, want <= 8", got)
	}
	if strings.Contains(string(encoded), token) || strings.Contains(apiErr.RawBody, token) {
		t.Fatalf("API error leaked token: body=%s raw=%q", encoded, apiErr.RawBody)
	}
	if len(apiErr.RawBody) > maxDiagnosticBody {
		t.Fatalf("raw body size = %d, want <= %d", len(apiErr.RawBody), maxDiagnosticBody)
	}
}

func TestBoundDiagnosticMapIsDeterministic(t *testing.T) {
	input := map[string]any{}
	for i := 0; i < 100; i++ {
		input[fmt.Sprintf("field-%03d", i)] = strings.Repeat("x", 100)
	}
	first, err := json.Marshal(BoundDiagnosticMap(input))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(BoundDiagnosticMap(input))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("bounded maps differ:\n%s\n%s", first, second)
	}
	if len(first) > maxDiagnosticBody {
		t.Fatalf("bounded map size = %d, want <= %d", len(first), maxDiagnosticBody)
	}
}

func diagnosticJSONDepth(value any) int {
	switch typed := value.(type) {
	case map[string]any:
		depth := 1
		for _, child := range typed {
			if childDepth := 1 + diagnosticJSONDepth(child); childDepth > depth {
				depth = childDepth
			}
		}
		return depth
	case []any:
		depth := 1
		for _, child := range typed {
			if childDepth := 1 + diagnosticJSONDepth(child); childDepth > depth {
				depth = childDepth
			}
		}
		return depth
	default:
		return 0
	}
}
