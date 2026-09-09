package openproject

import (
	"encoding/json"
	"fmt"
)

// DeepMergeJSON returns a deep copy of base with updates applied. JSON objects
// merge recursively, including HAL _links by relation key; scalar and array
// values in updates replace their counterparts.
func DeepMergeJSON(base, updates map[string]any) map[string]any {
	return deepMergeJSON(base, updates)
}

func deepMergeJSON(base, updates map[string]any) map[string]any {
	result := cloneJSONObject(base)
	for key, update := range updates {
		if current, ok := result[key].(map[string]any); ok {
			if overlay, ok := update.(map[string]any); ok {
				result[key] = deepMergeJSON(current, overlay)
				continue
			}
		}
		result[key] = cloneJSONValue(update)
	}
	return result
}

func cloneJSONObject(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = cloneJSONValue(item)
	}
	return result
}

func cloneJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneJSONObject(typed)
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = cloneJSONValue(item)
		}
		return result
	default:
		return value
	}
}

// ParseJSONOverlay parses one JSON object for use as a create/update overlay.
// Arrays, scalars, null, and malformed JSON are rejected before any request is
// made.
func ParseJSONOverlay(raw []byte) (map[string]any, error) {
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("invalid JSON overlay: %w", err)
	}
	object, ok := decoded.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("JSON overlay must be an object")
	}
	return object, nil
}

// ExtractValidationErrors returns the non-empty validationErrors object from a
// HAL form, or nil when the form has no validation errors.
func ExtractValidationErrors(form map[string]any) map[string]any {
	embedded, ok := form["_embedded"].(map[string]any)
	if !ok {
		return nil
	}
	errors, ok := embedded["validationErrors"].(map[string]any)
	if !ok || len(errors) == 0 {
		return nil
	}
	return cloneJSONObject(errors)
}

func embeddedObject(form map[string]any, key string) (map[string]any, bool) {
	embedded, ok := form["_embedded"].(map[string]any)
	if !ok {
		return nil, false
	}
	value, ok := embedded[key]
	if !ok {
		return nil, false
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	return object, true
}

func newFormAPIError(message string, form map[string]any, token string) *APIError {
	return newAPIError(0, message, form, "", token)
}

func newFormValidationError(form map[string]any, validationErrors map[string]any, context, token string) *ValidationError {
	errJSON, err := json.Marshal(validationErrors)
	message := context + " form validation failed"
	if err == nil {
		message += ": " + string(errJSON)
	}
	return &ValidationError{
		Message:          redactAndBoundDiagnosticString(message, token),
		Body:             redactMap(form, token),
		ValidationErrors: redactMap(validationErrors, token),
	}
}

// ResolveCommitHref validates and resolves a server-provided HAL commit link.
// It never constructs a fallback resource path when the link is absent.
func (c *Client) ResolveCommitHref(form map[string]any) (string, error) {
	links, ok := form["_links"].(map[string]any)
	if !ok {
		return "", newFormAPIError("No commit link on form", form, c.token)
	}
	commit, ok := links["commit"].(map[string]any)
	if !ok {
		return "", newFormAPIError("No commit link on form", form, c.token)
	}
	href, ok := commit["href"].(string)
	if !ok || href == "" {
		return "", newFormAPIError("No commit link on form", form, c.token)
	}
	return c.ResolveHref(href), nil
}
