// Package mcp implements the local, direct-API MCP boundary for jinna.
package mcp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/parada1104/jinna-provider/cmd/jinna/version"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

const serverName = "jinna-provider"

// HealthInput is intentionally empty: health accepts no caller-controlled URL,
// method, body, shell, file, or credential arguments.
type HealthInput struct{}

// Server is the local MCP server and its explicit tool registry.
type Server struct {
	sdkServer *sdk.Server
	client    *openproject.Client
}

// NewServer creates the local MCP server. Diagnostics are written only to the
// supplied writer; protocol messages always use the transport's writer.
func NewServer(client *openproject.Client, diagnostics io.Writer) *Server {
	if diagnostics == nil {
		diagnostics = io.Discard
	}
	logger := slog.New(slog.NewTextHandler(diagnostics, &slog.HandlerOptions{Level: slog.LevelError}))
	server := sdk.NewServer(&sdk.Implementation{
		Name:    serverName,
		Version: version.Version,
	}, &sdk.ServerOptions{
		Logger:       logger,
		Capabilities: &sdk.ServerCapabilities{},
	})
	instance := &Server{sdkServer: server, client: client}
	sdk.AddTool(server, &sdk.Tool{
		Name:        "health",
		Description: "Verify the configured OpenProject connection and return the authenticated user.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
	}, instance.health)
	registerReadTools(instance)
	registerWriteTools(instance)
	return instance
}

// Run serves one MCP session over the SDK's process stdio transport.
func (s *Server) Run(ctx context.Context) error {
	if s == nil || s.sdkServer == nil {
		return errors.New("mcp server is not initialized")
	}
	return normalizeSessionError(s.sdkServer.Run(ctx, &sdk.StdioTransport{}))
}

// RunTransport serves one MCP session over a caller-provided SDK transport.
// It is used by deterministic tests and does not change the production tool
// registry or transport policy.
func (s *Server) RunTransport(ctx context.Context, transport sdk.Transport) error {
	if s == nil || s.sdkServer == nil {
		return errors.New("mcp server is not initialized")
	}
	if transport == nil {
		return errors.New("mcp transport is required")
	}
	return normalizeSessionError(s.sdkServer.Run(ctx, transport))
}

// RunIO serves one MCP session over newline-delimited JSON using the SDK's
// injectable IOTransport. Production callers should use Run, while this form
// keeps process-level tests isolated from the host process's file descriptors.
func (s *Server) RunIO(ctx context.Context, reader io.Reader, writer io.Writer) error {
	if reader == nil || writer == nil {
		return errors.New("mcp reader and writer are required")
	}
	return s.RunTransport(ctx, &sdk.IOTransport{
		Reader: readCloser{Reader: reader},
		Writer: writeCloser{Writer: writer},
	})
}

func (s *Server) health(ctx context.Context, _ *sdk.CallToolRequest, _ HealthInput) (*sdk.CallToolResult, map[string]any, error) {
	if s == nil || s.sdkServer == nil {
		return nil, nil, errors.New("mcp server is not initialized")
	}
	if s.client == nil {
		return nil, nil, errors.New("health client is not configured")
	}
	data, err := s.client.GetMe(ctx)
	if err != nil {
		return nil, nil, err
	}
	return nil, data, nil
}

func normalizeSessionError(err error) error {
	if err != nil && strings.TrimSpace(err.Error()) == "server is closing: EOF" {
		return nil
	}
	return err
}

type readCloser struct{ io.Reader }

func (readCloser) Close() error { return nil }

type writeCloser struct{ io.Writer }

func (writeCloser) Close() error { return nil }
