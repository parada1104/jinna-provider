package openproject

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	maxDiagnosticBody          = 4096
	maxDiagnosticDepth         = 8
	maxDiagnosticString        = 1024
	diagnosticTruncationMarker = "[TRUNCATED]"
)

// APIError represents a non-2xx response or an invalid successful API body.
// Body and RawBody are redacted and bounded before they reach callers.
type APIError struct {
	StatusCode      int
	Message         string
	ErrorIdentifier string
	Body            map[string]any
	RawBody         string
}

func (e *APIError) Error() string {
	if e == nil {
		return "OpenProject API error"
	}
	message := e.Message
	if message == "" {
		message = fmt.Sprintf("HTTP %d", e.StatusCode)
	}
	if e.StatusCode > 0 && !strings.HasPrefix(message, "HTTP ") && !strings.HasPrefix(message, "Expected ") {
		message = fmt.Sprintf("HTTP %d: %s", e.StatusCode, message)
	}
	if e.ErrorIdentifier != "" {
		message += " (" + e.ErrorIdentifier + ")"
	}
	if e.RawBody != "" && e.Message == "" {
		message += ": " + e.RawBody
	}
	return message
}

// Kind permits boundary packages to classify errors without inspecting text.
func (e *APIError) Kind() string { return "api" }

// TransportError represents a network, timeout, cancellation, or response
// body read failure. It deliberately excludes request headers from diagnostics.
type TransportError struct {
	Operation string
	URL       string
	Cause     error
}

type redactedError struct {
	message string
	cause   error
}

func (e *redactedError) Error() string { return e.message }
func (e *redactedError) Unwrap() error { return e.cause }

func (e *TransportError) Error() string {
	if e == nil {
		return "OpenProject transport error"
	}
	if e.Cause == nil {
		return fmt.Sprintf("OpenProject transport error during %s", e.Operation)
	}
	if e.URL == "" {
		return fmt.Sprintf("OpenProject transport error during %s: %v", e.Operation, e.Cause)
	}
	return fmt.Sprintf("OpenProject transport error during %s %s: %v", e.Operation, e.URL, e.Cause)
}

func (e *TransportError) Unwrap() error { return e.Cause }
func (e *TransportError) Kind() string  { return "transport" }

// ValidationError identifies a server-side form validation failure while
// retaining a redacted, bounded form response and extracted errors for callers
// that need to inspect the HAL object.
type ValidationError struct {
	Message          string
	Body             map[string]any
	ValidationErrors map[string]any
}

func (e *ValidationError) Error() string {
	if e == nil || e.Message == "" {
		return "OpenProject validation error"
	}
	return e.Message
}

func (e *ValidationError) Kind() string { return "validation" }

func newAPIError(status int, message string, body map[string]any, rawBody, token string) *APIError {
	cleanBody := redactMap(body, token)
	cleanRaw := redactAndBound(rawBody, token)
	identifier := ""
	if cleanBody != nil {
		if value, ok := cleanBody["message"].(string); ok && value != "" {
			message = value
		}
		if value, ok := cleanBody["errorIdentifier"].(string); ok {
			identifier = value
		}
	}
	message = redactAndBoundDiagnosticString(message, token)
	return &APIError{
		StatusCode:      status,
		Message:         message,
		ErrorIdentifier: identifier,
		Body:            cleanBody,
		RawBody:         cleanRaw,
	}
}

func redactMap(input map[string]any, token string) map[string]any {
	if input == nil {
		return nil
	}
	value := sanitizeDiagnosticValue(input, token, 0)
	output, _ := value.(map[string]any)
	return boundDiagnosticObject(output)
}

// BoundDiagnosticMap applies the same deterministic size, depth, and string
// limits used by API errors to a boundary-specific structured error object.
// Callers should use it after adding fields such as statusCode or operation so
// the complete object, rather than each nested value independently, is safe.
func BoundDiagnosticMap(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	value := sanitizeDiagnosticValue(input, "", 0)
	output, _ := value.(map[string]any)
	return boundDiagnosticObject(output)
}

func sanitizeDiagnosticValue(value any, token string, depth int) any {
	switch typed := value.(type) {
	case string:
		return redactAndBoundDiagnosticString(typed, token)
	case map[string]any:
		if depth >= maxDiagnosticDepth {
			return diagnosticTruncationMarker
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		result := make(map[string]any, len(typed))
		for _, key := range keys {
			cleanKey := redactAndBoundDiagnosticString(key, token)
			result[cleanKey] = sanitizeDiagnosticValue(typed[key], token, depth+1)
		}
		return result
	case []any:
		if depth >= maxDiagnosticDepth {
			return diagnosticTruncationMarker
		}
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = sanitizeDiagnosticValue(item, token, depth+1)
		}
		return result
	default:
		return value
	}
}

func boundDiagnosticObject(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	if diagnosticJSONSize(input) <= maxDiagnosticBody {
		return input
	}

	output := make(map[string]any)
	added := make(map[string]bool)
	truncated := false
	add := func(key string, value any, required bool) {
		output[key] = value
		if diagnosticJSONSize(output) <= maxDiagnosticBody {
			added[key] = true
			return
		}
		delete(output, key)
		truncated = true
		if required {
			output[key] = diagnosticTruncationMarker
			if diagnosticJSONSize(output) > maxDiagnosticBody {
				delete(output, key)
			}
		}
	}

	// Keep the fields consumed by CLI/MCP callers before optional server data.
	for _, key := range []string{"message", "errorIdentifier", "statusCode"} {
		if value, ok := input[key]; ok {
			add(key, value, true)
		}
	}

	keys := make([]string, 0, len(input))
	for key := range input {
		if !added[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		add(key, input[key], false)
	}
	if truncated {
		output["_jinnaDiagnosticTruncated"] = true
		if diagnosticJSONSize(output) > maxDiagnosticBody {
			delete(output, "_jinnaDiagnosticTruncated")
		}
	}
	return output
}

func diagnosticJSONSize(value any) int {
	encoded, err := json.Marshal(value)
	if err != nil {
		return maxDiagnosticBody + 1
	}
	return len(encoded)
}

func redactAndBoundDiagnosticString(value, token string) string {
	value = redactString(value, token)
	return truncateDiagnosticString(value, maxDiagnosticString)
}

func redactAndBound(value, token string) string {
	value = redactString(value, token)
	return truncateDiagnosticString(value, maxDiagnosticBody)
}

func redactString(value, token string) string {
	if token != "" {
		return strings.ReplaceAll(value, token, "[REDACTED]")
	}
	return value
}

func truncateDiagnosticString(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	const suffix = "…"
	if limit <= len(suffix) {
		return value[:limit]
	}
	return value[:limit-len(suffix)] + suffix
}

func wrapTransport(operation, target string, cause error, token string) error {
	if cause == nil {
		return nil
	}
	cleanTarget := redactAndBound(target, token)
	if token != "" && strings.Contains(cause.Error(), token) {
		cause = &redactedError{message: redactAndBound(cause.Error(), token), cause: cause}
	}
	return &TransportError{Operation: operation, URL: cleanTarget, Cause: cause}
}
