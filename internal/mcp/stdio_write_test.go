package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStdioToolsListAndWriteCallRemainProtocolOnly(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusOK, `{"ok":true}`), nil
	})
	fixture := newStdioFixture()
	server := NewServer(client, fixture.stderr())
	fixture.enqueue(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"fixture","version":"1"}}}`)
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.RunIO(context.Background(), fixture, fixture) }()

	fixture.waitForWrite(t)
	fixture.enqueue(`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`)
	fixture.enqueue(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	fixture.waitForWrite(t)
	fixture.enqueue(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"work_package_watchers_add","arguments":{"work_package_id":10,"user_id":2}}}`)
	deadline := time.After(5 * time.Second)
	for !strings.Contains(fixture.stdout(), `"id":3`) {
		select {
		case <-fixture.writes:
		case <-deadline:
			t.Fatal("stdio fixture did not observe tools/call response")
		}
	}
	fixture.closeInput()

	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("RunIO() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunIO() did not stop after input close")
	}
	stdout := fixture.stdout()
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		var message map[string]any
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			t.Fatalf("stdout line %q is not JSON: %v", line, err)
		}
		if message["jsonrpc"] != "2.0" {
			t.Fatalf("stdout line = %s, want JSON-RPC version", line)
		}
	}
	if !strings.Contains(stdout, `"id":3`) || !strings.Contains(stdout, `"structuredContent"`) {
		t.Fatalf("stdout = %q, want tools/call response", stdout)
	}
	if strings.Contains(stdout, "level=") || strings.Contains(stdout, "server run") {
		t.Fatalf("stdout contains diagnostics: %q", stdout)
	}
}
