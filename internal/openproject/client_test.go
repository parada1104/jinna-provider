package openproject

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/parada1104/jinna-provider/internal/config"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testConfig(auth config.AuthMode) config.Config {
	return config.Config{
		BaseURL:   "https://op.example.test",
		APIToken:  "token-value",
		Auth:      auth,
		APIV3Root: "https://op.example.test/api/v3",
		WebOrigin: "https://op.example.test",
	}
}

func TestResolveHref(t *testing.T) {
	client, err := NewClient(testConfig(config.AuthBasic))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	for _, tt := range []struct {
		name, href, want string
	}{
		{"absolute", "https://other.example/api/v3/x", "https://other.example/api/v3/x"},
		{"api relative", "/api/v3/projects/1", "https://op.example.test/api/v3/projects/1"},
		{"root relative", "api/v3/projects/1", "https://op.example.test/api/v3/projects/1"},
		{"relative resource", "/projects/1", "https://op.example.test/projects/1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := client.ResolveHref(tt.href); got != tt.want {
				t.Fatalf("ResolveHref(%q) = %q, want %q", tt.href, got, tt.want)
			}
		})
	}
}

func TestRequestJSONSendsAuthHeadersURLQueryAndBody(t *testing.T) {
	for _, tt := range []struct {
		name, auth, wantAuthorization string
	}{
		{"basic", "basic", "Basic " + base64.StdEncoding.EncodeToString([]byte("apikey:token-value"))},
		{"bearer", "bearer", "Bearer token-value"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var seen *http.Request
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				seen = r.Clone(r.Context())
				body, _ := io.ReadAll(r.Body)
				seen.Body = io.NopCloser(strings.NewReader(string(body)))
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"_type":"Result","unknown":true}`)),
					Request:    r,
				}, nil
			})
			cfg := testConfig(config.AuthMode(tt.auth))
			client, err := NewClient(cfg, WithTransport(transport))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			got, err := client.RequestJSON(context.Background(), http.MethodPost, "/render/markdown", map[string]any{"text": "**hi**"}, url.Values{"pageSize": {"25"}, "filters": {`[{"status_id":{"operator":"o"}}]`}})
			if err != nil {
				t.Fatalf("RequestJSON() error = %v", err)
			}
			if !got["unknown"].(bool) {
				t.Fatal("RequestJSON() did not preserve unknown field")
			}
			if seen == nil {
				t.Fatal("transport saw no request")
			}
			if seen.Method != http.MethodPost || seen.URL.String() != "https://op.example.test/api/v3/render/markdown?filters=%5B%7B%22status_id%22%3A%7B%22operator%22%3A%22o%22%7D%7D%5D&pageSize=25" {
				t.Fatalf("request = %s %s", seen.Method, seen.URL)
			}
			if seen.Header.Get("Accept") != "application/hal+json, application/json" {
				t.Fatalf("Accept = %q", seen.Header.Get("Accept"))
			}
			if seen.Header.Get("User-Agent") != "jinna-provider/0.1.0" {
				t.Fatalf("User-Agent = %q", seen.Header.Get("User-Agent"))
			}
			if seen.Header.Get("Authorization") != tt.wantAuthorization {
				t.Fatalf("Authorization = %q, want %q", seen.Header.Get("Authorization"), tt.wantAuthorization)
			}
			if seen.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("Content-Type = %q", seen.Header.Get("Content-Type"))
			}
		})
	}
}

func TestRequestJSONEmptyBodyAndRejectsNonObjectSuccess(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		wantError  bool
	}{
		{"empty", "", false},
		{"null", "null", true},
		{"array", "[]", true},
		{"scalar", `"value"`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tt.body)), Request: r}, nil
			})))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			got, err := client.RequestJSON(context.Background(), http.MethodGet, "/users/me", nil, nil)
			if tt.wantError {
				if err == nil {
					t.Fatal("RequestJSON() error = nil, want API error")
				}
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("RequestJSON() error = %T, want *APIError", err)
				}
				return
			}
			if err != nil || len(got) != 0 {
				t.Fatalf("RequestJSON() = %#v, %v; want empty object", got, err)
			}
		})
	}
}

func TestRequestJSONPreservesAPIErrorDetailsWithoutToken(t *testing.T) {
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"message":"credentials rejected","errorIdentifier":"urn:test:unauthenticated","detail":"token-value"}`)),
			Request:    r,
		}, nil
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	_, err = client.RequestJSON(context.Background(), http.MethodGet, "/users/me", nil, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("RequestJSON() error = %T, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusUnauthorized || apiErr.Message != "credentials rejected" || apiErr.ErrorIdentifier != "urn:test:unauthenticated" {
		t.Fatalf("APIError = %#v", apiErr)
	}
	if strings.Contains(err.Error(), "token-value") || strings.Contains(apiErr.RawBody, "token-value") {
		t.Fatalf("API error leaked token: %v / %q", err, apiErr.RawBody)
	}
	if apiErr.Body["detail"] != "[REDACTED]" {
		t.Fatalf("APIError.Body detail = %#v, want redacted", apiErr.Body["detail"])
	}
}

func TestRequestJSONTransportCancellationIsTypedAndNotRetried(t *testing.T) {
	var calls atomic.Int32
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, context.Canceled
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	_, err = client.RequestJSON(context.Background(), http.MethodPost, "/write", map[string]any{"value": 1}, nil)
	var transportErr *TransportError
	if !errors.As(err, &transportErr) {
		t.Fatalf("RequestJSON() error = %T, want *TransportError", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RequestJSON() error = %v, want context cancellation", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("transport calls = %d, want 1 (no automatic retries)", calls.Load())
	}
}

func TestRequestJSONFollowsRedirects(t *testing.T) {
	var finalCalls atomic.Int32
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		finalCalls.Add(1)
		if r.URL.Path != "/api/v3/users/me" {
			t.Errorf("final path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1}`)
	}))
	t.Cleanup(final.Close)
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL+"/api/v3/users/me", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirect.Close)
	base, _ := url.Parse(redirect.URL)
	cfg := testConfig(config.AuthBasic)
	cfg.BaseURL = redirect.URL
	cfg.APIV3Root = redirect.URL + "/api/v3"
	cfg.WebOrigin = base.Scheme + "://" + base.Host
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	got, err := client.RequestJSON(context.Background(), http.MethodGet, "/users/me", nil, nil)
	if err != nil || got["id"] != float64(1) {
		t.Fatalf("RequestJSON() = %#v, %v", got, err)
	}
	if finalCalls.Load() != 1 {
		t.Fatalf("final calls = %d, want 1", finalCalls.Load())
	}
}

func TestRequestJSONHonorsContextDeadline(t *testing.T) {
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	_, err = client.RequestJSON(ctx, http.MethodGet, "/slow", nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("RequestJSON() error = %v, want deadline exceeded", err)
	}
	var transportErr *TransportError
	if !errors.As(err, &transportErr) {
		t.Fatalf("RequestJSON() error = %T, want *TransportError", err)
	}
}

func TestRequestJSONDoesNotDuplicateAPIRoot(t *testing.T) {
	cfg, err := config.New("https://op.example.test/api/v3", "token-value", config.AuthBasic)
	if err != nil {
		t.Fatal(err)
	}
	var requestPath string
	client, err := NewClient(cfg, WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPath = r.URL.Path
		return &http.Response{StatusCode: http.StatusNoContent, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	if _, err := client.RequestJSON(context.Background(), http.MethodGet, "/users/me", nil, nil); err != nil {
		t.Fatalf("RequestJSON() error = %v", err)
	}
	if requestPath != "/api/v3/users/me" {
		t.Fatalf("request path = %q, want /api/v3/users/me", requestPath)
	}
}
