package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/parada1104/jinna-provider/internal/config"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

func TestServerNegotiatesInitializeAndListsOnlyExplicitReadTools(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusOK, `{"id":7,"name":"Ada"}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result := session.InitializeResult()
	if result == nil {
		t.Fatal("InitializeResult() = nil")
	}
	if result.ProtocolVersion == "" {
		t.Fatal("InitializeResult().ProtocolVersion is empty")
	}
	if result.Capabilities == nil || result.Capabilities.Tools == nil {
		t.Fatalf("InitializeResult().Capabilities = %#v, want tools capability", result.Capabilities)
	}
	if result.ServerInfo == nil || result.ServerInfo.Name != "jinna-provider" {
		t.Fatalf("InitializeResult().ServerInfo = %#v", result.ServerInfo)
	}

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	if got := toolNames(tools.Tools); !reflect.DeepEqual(got, allToolNames) {
		t.Fatalf("ListTools() names = %v, want %v", got, allToolNames)
	}
	for _, tool := range tools.Tools {
		if tool.InputSchema == nil {
			t.Fatalf("%s tool has no typed input schema", tool.Name)
		}
		if containsToolName(readToolNames, tool.Name) && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
			t.Fatalf("%s annotations = %#v, want readOnlyHint", tool.Name, tool.Annotations)
		}
	}
	if schema := marshalJSON(t, tools.Tools[0].InputSchema); !strings.Contains(schema, "object") {
		t.Fatalf("input schema = %s, want object schema", schema)
	}
}

func TestHealthToolUsesSharedOpenProjectClient(t *testing.T) {
	const token = "health-secret"
	var gotRequest *http.Request
	client := newTestClientWithToken(t, token, func(request *http.Request) (*http.Response, error) {
		gotRequest = request
		return jsonResponse(http.StatusOK, `{"id":7,"name":"Ada","customField":"retained"}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "health"})
	if err != nil {
		t.Fatalf("CallTool(health) error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool(health) returned tool error: %#v", result.Content)
	}
	output, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("StructuredContent type = %T, want map[string]any", result.StructuredContent)
	}
	if output["customField"] != "retained" {
		t.Fatalf("StructuredContent = %#v, want unknown fields retained", output)
	}
	if gotRequest == nil || gotRequest.Method != http.MethodGet || gotRequest.URL.Path != "/api/v3/users/me" {
		t.Fatalf("shared client request = %#v, want GET /api/v3/users/me", gotRequest)
	}
	if got := gotRequest.Header.Get("Authorization"); got == "" || !strings.Contains(got, "YXBpa2V5") {
		t.Fatalf("Authorization = %q, want shared basic auth", got)
	}
	if strings.Contains(marshalJSON(t, result), token) {
		t.Fatalf("tool result contains token %q: %s", token, marshalJSON(t, result))
	}
}

func TestHealthToolRejectsUnknownArgumentsAndUnknownTool(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusOK, `{"id":7}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	if _, err := session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "health",
		Arguments: map[string]any{"url": "https://arbitrary.invalid"},
	}); err == nil {
		t.Fatal("CallTool(health with arbitrary URL) error = nil")
	}
	if _, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "arbitrary_request"}); err == nil {
		t.Fatal("CallTool(unknown) error = nil")
	}
}

func TestHealthToolRedactsConfigurationAndAPIErrorDetails(t *testing.T) {
	const token = "do-not-leak-token"
	client := newTestClientWithToken(t, token, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusUnauthorized, `{"message":"invalid do-not-leak-token","errorIdentifier":"auth-do-not-leak-token"}`), nil
	})
	session, closeSession := connectTestSession(t, client)
	defer closeSession()

	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "health"})
	if err != nil {
		t.Fatalf("CallTool(health) error = %v, want tool error result", err)
	}
	if !result.IsError {
		t.Fatal("CallTool(health) IsError = false, want true")
	}
	encoded := marshalJSON(t, result)
	if strings.Contains(encoded, token) {
		t.Fatalf("tool error contains token %q: %s", token, encoded)
	}
	if !strings.Contains(encoded, "[REDACTED]") {
		t.Fatalf("tool error = %s, want redaction marker", encoded)
	}
}

func TestStdioIOProtocolKeepsStdoutProtocolOnly(t *testing.T) {
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		return jsonResponse(http.StatusOK, `{"id":7}`), nil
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
	fixture.closeInput()

	select {
	case err := <-serverDone:
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("RunIO() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunIO() did not stop after input close")
	}

	stdout := fixture.stdout()
	if stdout == "" {
		t.Fatal("RunIO() wrote no protocol responses")
	}
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		var message map[string]any
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			t.Fatalf("stdout line %q is not JSON: %v", line, err)
		}
		if message["jsonrpc"] != "2.0" {
			t.Fatalf("stdout line = %s, want JSON-RPC version", line)
		}
	}
	if strings.Contains(stdout, "level=") || strings.Contains(stdout, "server run") {
		t.Fatalf("stdout contains diagnostics: %q", stdout)
	}
	if got := fixture.events(); !eventsInOrder(got, "input", "write", "input", "write", "close") {
		t.Fatalf("stdio event order = %v, want responses before subsequent input and session close", got)
	}
}

func TestStdioMalformedJSONReturnsProtocolErrorWithoutHealthRequest(t *testing.T) {
	var requests int
	client := newTestClient(t, func(request *http.Request) (*http.Response, error) {
		requests++
		return jsonResponse(http.StatusOK, `{"id":7}`), nil
	})
	server := NewServer(client, io.Discard)
	var stdout bytes.Buffer
	err := server.RunIO(context.Background(), strings.NewReader("not-json\n"), &stdout)
	if err == nil {
		t.Fatal("RunIO(malformed JSON) error = nil, want protocol error")
	}
	if requests != 0 {
		t.Fatalf("malformed JSON made %d HTTP requests", requests)
	}
}

type stdioFixture struct {
	chunks       chan []byte
	writes       chan struct{}
	closed       chan struct{}
	stderrBuffer bytes.Buffer

	closeOnce sync.Once
	mu        sync.Mutex
	pending   []byte
	stdoutBuf bytes.Buffer
	eventLog  []string
}

func newStdioFixture() *stdioFixture {
	return &stdioFixture{
		chunks: make(chan []byte, 8),
		writes: make(chan struct{}, 8),
		closed: make(chan struct{}),
	}
}

func (f *stdioFixture) enqueue(message string) {
	f.mu.Lock()
	f.eventLog = append(f.eventLog, "input")
	f.mu.Unlock()
	f.chunks <- []byte(message + "\n")
}

func (f *stdioFixture) Read(p []byte) (int, error) {
	for {
		f.mu.Lock()
		if len(f.pending) > 0 {
			n := copy(p, f.pending)
			f.pending = f.pending[n:]
			f.mu.Unlock()
			return n, nil
		}
		f.mu.Unlock()

		select {
		case <-f.closed:
			return 0, io.EOF
		case chunk := <-f.chunks:
			if len(chunk) == 0 {
				continue
			}
			f.mu.Lock()
			f.pending = chunk
			f.mu.Unlock()
		}
	}
}

func (f *stdioFixture) Write(p []byte) (int, error) {
	f.mu.Lock()
	_, _ = f.stdoutBuf.Write(p)
	f.eventLog = append(f.eventLog, "write")
	f.mu.Unlock()
	f.writes <- struct{}{}
	return len(p), nil
}

func (f *stdioFixture) Close() error {
	f.closeOnce.Do(func() {
		f.mu.Lock()
		f.eventLog = append(f.eventLog, "close")
		f.mu.Unlock()
		close(f.closed)
	})
	return nil
}

func (f *stdioFixture) closeInput() { _ = f.Close() }

func (f *stdioFixture) waitForWrite(t *testing.T) {
	t.Helper()
	select {
	case <-f.writes:
	case <-time.After(5 * time.Second):
		t.Fatal("stdio fixture did not observe a protocol response")
	}
}

func (f *stdioFixture) stdout() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stdoutBuf.String()
}

func (f *stdioFixture) stderr() io.Writer { return &f.stderrBuffer }

func (f *stdioFixture) events() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.eventLog...)
}

func toolNames(tools []*sdk.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}

func eventsInOrder(events []string, want ...string) bool {
	if len(events) < len(want) {
		return false
	}
	position := 0
	for _, event := range events {
		if event == want[position] {
			position++
			if position == len(want) {
				return true
			}
		}
	}
	return false
}

func connectTestSession(t *testing.T, client *openproject.Client) (*sdk.ClientSession, func()) {
	t.Helper()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	server := NewServer(client, io.Discard)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.RunTransport(ctx, serverTransport) }()

	mcpClient := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "test"}, nil)
	session, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("Client.Connect() error = %v", err)
	}
	return session, func() {
		_ = session.Close()
		cancel()
		select {
		case <-serverDone:
		case <-time.After(5 * time.Second):
			t.Error("server did not stop")
		}
	}
}

func newTestClient(t *testing.T, roundTrip func(*http.Request) (*http.Response, error)) *openproject.Client {
	return newTestClientWithToken(t, "test-token", roundTrip)
}

func newTestClientWithToken(t *testing.T, token string, roundTrip func(*http.Request) (*http.Response, error)) *openproject.Client {
	t.Helper()
	cfg, err := config.New("https://op.example.test", token, config.AuthBasic)
	if err != nil {
		t.Fatalf("config.New() error = %v", err)
	}
	client, err := openproject.NewClient(cfg, openproject.WithTransport(roundTripFunc(roundTrip)))
	if err != nil {
		t.Fatalf("openproject.NewClient() error = %v", err)
	}
	t.Cleanup(client.Close)
	return client
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    &http.Request{URL: &url.URL{Scheme: "https", Host: "op.example.test"}},
	}
}

func marshalJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%T) error = %v", value, err)
	}
	return string(encoded)
}
