// Package openproject implements the shared OpenProject APIv3 transport.
package openproject

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/parada1104/jinna-provider/internal/config"
)

const (
	defaultTimeout = 60 * time.Second
	userAgent      = "jinna-provider/0.1.0"
)

// ClientOption customizes transport behavior without changing endpoint code.
type ClientOption func(*clientOptions)

type clientOptions struct {
	httpClient *http.Client
	transport  http.RoundTripper
	timeout    time.Duration
	userAgent  string
}

// WithTransport installs a RoundTripper, primarily for deterministic tests.
func WithTransport(transport http.RoundTripper) ClientOption {
	return func(options *clientOptions) { options.transport = transport }
}

// WithHTTPClient supplies a client whose redirect policy may be preserved.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(options *clientOptions) { options.httpClient = httpClient }
}

// WithTimeout overrides the 60-second default request timeout.
func WithTimeout(timeout time.Duration) ClientOption {
	return func(options *clientOptions) { options.timeout = timeout }
}

// WithUserAgent overrides the versioned provider user-agent.
func WithUserAgent(value string) ClientOption {
	return func(options *clientOptions) { options.userAgent = value }
}

// Client is the shared HTTP/APIv3 transport used by future CLI and MCP
// boundaries. It does not retry requests, including writes.
type Client struct {
	cfg        config.Config
	httpClient *http.Client
	token      string
	userAgent  string
}

// NewClient validates configuration and creates a cancellable HTTP client.
func NewClient(cfg config.Config, options ...ClientOption) (*Client, error) {
	normalized, err := config.New(cfg.BaseURL, cfg.APIToken, cfg.Auth)
	if err != nil {
		return nil, err
	}
	cfg = normalized
	settings := clientOptions{timeout: defaultTimeout, userAgent: userAgent}
	for _, option := range options {
		if option != nil {
			option(&settings)
		}
	}

	var httpClient http.Client
	if settings.httpClient != nil {
		httpClient = *settings.httpClient
	} else {
		httpClient = http.Client{}
	}
	if settings.transport != nil {
		httpClient.Transport = settings.transport
	}
	if httpClient.Timeout == 0 {
		httpClient.Timeout = settings.timeout
	}
	if httpClient.CheckRedirect == nil {
		// Follow redirects (up to 10 hops) only for GET and HEAD requests.
		// Mutating requests (POST, PATCH, DELETE, PUT, etc.) must never be
		// replayed across a 307/308 redirect and instead surface as *APIError.
		httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) == 0 || (via[0].Method != http.MethodGet && via[0].Method != http.MethodHead) {
				return http.ErrUseLastResponse
			}
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			return nil
		}
	}
	return &Client{cfg: cfg, httpClient: &httpClient, token: cfg.APIToken, userAgent: settings.userAgent}, nil
}

// Close releases idle connections held by the underlying transport.
func (c *Client) Close() {
	if c != nil && c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
}

// Config returns a copy of the validated configuration. Callers should not
// log APIToken.
func (c *Client) Config() config.Config { return c.cfg }

// ResolveHref resolves a HAL href against the configured web origin. Absolute
// HTTP(S) links are preserved as-is.
func (c *Client) ResolveHref(href string) string {
	if href == "" {
		return c.cfg.WebOrigin
	}
	parsed, err := url.Parse(href)
	if err == nil && parsed.IsAbs() && parsed.Host != "" {
		return href
	}
	origin, err := url.Parse(strings.TrimRight(c.cfg.WebOrigin, "/") + "/")
	if err != nil {
		return strings.TrimRight(c.cfg.WebOrigin, "/") + "/" + strings.TrimLeft(href, "/")
	}
	if parsed == nil {
		parsed = &url.URL{Path: href}
	} else if parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == "" {
		parsed.Path = href
	}
	parsed.Path = strings.TrimLeft(parsed.Path, "/")
	return origin.ResolveReference(parsed).String()
}

// RequestJSON sends one API request and decodes a JSON object. A successful
// empty response is represented as an empty map. No request is retried.
func (c *Client) RequestJSON(ctx context.Context, method, pathOrURL string, jsonBody any, params url.Values) (map[string]any, error) {
	target := c.requestURL(pathOrURL)
	var body io.Reader
	if jsonBody != nil {
		encoded, err := json.Marshal(jsonBody)
		if err != nil {
			return nil, newAPIError(0, "could not encode JSON request body", nil, err.Error(), c.token)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, strings.ToUpper(method), target, body)
	if err != nil {
		return nil, wrapTransport("create request", target, err, c.token)
	}
	if params != nil {
		query := request.URL.Query()
		for key, values := range params {
			for _, value := range values {
				query.Add(key, value)
			}
		}
		request.URL.RawQuery = query.Encode()
	}
	request.Header.Set("Accept", "application/hal+json, application/json")
	request.Header.Set("User-Agent", c.userAgent)
	if c.cfg.Auth == config.AuthBearer {
		request.Header.Set("Authorization", "Bearer "+c.token)
	} else {
		raw := base64.StdEncoding.EncodeToString([]byte("apikey:" + c.token))
		request.Header.Set("Authorization", "Basic "+raw)
	}
	if jsonBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, wrapTransport("request", target, err, c.token)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, wrapTransport("read response", target, err, c.token)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, c.apiError(response.StatusCode, raw)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, newAPIError(response.StatusCode, "invalid JSON response", nil, string(raw), c.token)
	}
	object, ok := decoded.(map[string]any)
	if !ok {
		return nil, newAPIError(response.StatusCode, "Expected JSON object in response", nil, string(raw), c.token)
	}
	return object, nil
}

func (c *Client) apiError(status int, raw []byte) *APIError {
	var body map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	return newAPIError(status, "", body, string(raw), c.token)
}

func (c *Client) requestURL(pathOrURL string) string {
	parsed, err := url.Parse(pathOrURL)
	if err == nil && parsed.IsAbs() && parsed.Host != "" {
		return pathOrURL
	}
	if pathOrURL == "/api/v3" || strings.HasPrefix(pathOrURL, "/api/v3/") {
		return c.ResolveHref(pathOrURL)
	}
	root := strings.TrimRight(c.cfg.APIV3Root, "/")
	if strings.HasPrefix(pathOrURL, "/") {
		return root + pathOrURL
	}
	return root + "/" + pathOrURL
}
