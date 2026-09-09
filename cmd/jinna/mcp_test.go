package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunMCPHelpDoesNotStartProtocol(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runMCP([]string{"--help"}, strings.NewReader(""), &stdout, &stderr, false); code != 0 {
		t.Fatalf("runMCP(--help) code = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "Usage: jinna mcp") {
		t.Fatalf("stdout = %q, want MCP usage", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunMCPRejectsUnknownOptionBeforeConfiguration(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runMCP([]string{"--arbitrary-url", "https://example.invalid"}, strings.NewReader(""), &stdout, &stderr, false); code != 2 {
		t.Fatalf("runMCP(unknown option) code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "unknown option") {
		t.Fatalf("stderr = %q, want usage error", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want protocol-free output", stdout.String())
	}
}

func TestRunMCPConfigurationErrorDoesNotLeakToken(t *testing.T) {
	const token = "mcp-config-secret"
	t.Setenv("OPENPROJECT_BASE_URL", "")
	t.Setenv("OPENPROJECT_API_TOKEN", token)
	t.Setenv("OPENPROJECT_AUTH", "basic")
	var stdout, stderr bytes.Buffer
	if code := runMCP(nil, strings.NewReader(""), &stdout, &stderr, false); code != 2 {
		t.Fatalf("runMCP(missing base URL) code = %d, want 2", code)
	}
	if strings.Contains(stderr.String(), token) || strings.Contains(stdout.String(), token) {
		t.Fatalf("configuration output leaked token %q: stdout=%q stderr=%q", token, stdout.String(), stderr.String())
	}
}
