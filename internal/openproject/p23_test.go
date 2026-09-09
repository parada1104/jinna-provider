package openproject

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/parada1104/jinna-provider/internal/config"
)

func TestWorkPackageCollaborationEndpoints(t *testing.T) {
	type recordedRequest struct {
		method string
		path   string
		query  string
		body   string
	}
	var requests []recordedRequest
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		requests = append(requests, recordedRequest{
			method: r.Method,
			path:   r.URL.Path,
			query:  r.URL.RawQuery,
			body:   string(body),
		})
		switch r.URL.Path {
		case "/api/v3/work_packages/10/watchers":
			if r.Method == http.MethodGet {
				return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":2,"unknown":"kept"}]}}`, r), nil
			}
		case "/api/v3/work_packages/10/watchers/2":
			if r.Method == http.MethodPost {
				return endpointResponse(http.StatusOK, `{"id":2,"name":"PM"}`, r), nil
			}
			if r.Method == http.MethodDelete {
				return endpointResponse(http.StatusNoContent, "", r), nil
			}
		case "/api/v3/work_packages/10/relations":
			if r.Method == http.MethodGet {
				return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":12,"type":"follows","_links":{"to":{"href":"/api/v3/work_packages/99"}}}]}}`, r), nil
			}
			if r.Method == http.MethodPost {
				return endpointResponse(http.StatusOK, `{"id":13,"type":"follows"}`, r), nil
			}
		case "/api/v3/relations/13":
			if r.Method == http.MethodDelete {
				return endpointResponse(http.StatusNoContent, "", r), nil
			}
		}
		return endpointResponse(http.StatusNotFound, `{"message":"unexpected request"}`, r), nil
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	ctx := context.Background()
	watchers, err := client.ListWorkPackageWatchers(ctx, 10)
	if err != nil || watchers["_embedded"] == nil || watchers["_embedded"].(map[string]any)["elements"] == nil {
		t.Fatalf("ListWorkPackageWatchers() = %#v, %v", watchers, err)
	}
	added, err := client.AddWorkPackageWatcher(ctx, 10, 2)
	if err != nil || added["id"] != float64(2) {
		t.Fatalf("AddWorkPackageWatcher() = %#v, %v", added, err)
	}
	removed, err := client.RemoveWorkPackageWatcher(ctx, 10, 2)
	if err != nil || len(removed) != 0 {
		t.Fatalf("RemoveWorkPackageWatcher() = %#v, %v; want empty object", removed, err)
	}
	relations, err := client.ListWorkPackageRelations(ctx, 10)
	if err != nil || relations["_embedded"] == nil {
		t.Fatalf("ListWorkPackageRelations() = %#v, %v", relations, err)
	}
	addedRelation, err := client.AddWorkPackageRelation(ctx, 10, 99, "follows")
	if err != nil || addedRelation["id"] != float64(13) {
		t.Fatalf("AddWorkPackageRelation() = %#v, %v", addedRelation, err)
	}
	removedRelation, err := client.RemoveRelation(ctx, 13)
	if err != nil || len(removedRelation) != 0 {
		t.Fatalf("RemoveRelation() = %#v, %v; want empty object", removedRelation, err)
	}

	want := []recordedRequest{
		{method: http.MethodGet, path: "/api/v3/work_packages/10/watchers"},
		{method: http.MethodPost, path: "/api/v3/work_packages/10/watchers/2"},
		{method: http.MethodDelete, path: "/api/v3/work_packages/10/watchers/2"},
		{method: http.MethodGet, path: "/api/v3/work_packages/10/relations"},
		{method: http.MethodPost, path: "/api/v3/work_packages/10/relations", body: `{"_links":{"to":{"href":"/api/v3/work_packages/99"}},"type":"follows"}`},
		{method: http.MethodDelete, path: "/api/v3/relations/13"},
	}
	if len(requests) != len(want) {
		t.Fatalf("requests = %#v, want %d requests", requests, len(want))
	}
	for i := range want {
		if requests[i] != want[i] {
			t.Errorf("request %d = %#v, want %#v", i, requests[i], want[i])
		}
	}
}

func TestTimeMembershipsRenderEndpoints(t *testing.T) {
	type recordedRequest struct {
		method string
		path   string
		query  string
		body   string
	}
	var requests []recordedRequest
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		requests = append(requests, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, string(body)})
		switch r.URL.Path {
		case "/api/v3/time_entries":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":1,"unknown":true}]}}`, r), nil
		case "/api/v3/time_entries/1":
			return endpointResponse(http.StatusOK, `{"id":1,"spentOn":"2026-03-26"}`, r), nil
		case "/api/v3/memberships":
			return endpointResponse(http.StatusOK, `{"_type":"Collection","_embedded":{"elements":[{"id":5}]}}`, r), nil
		case "/api/v3/render/markdown":
			return endpointResponse(http.StatusOK, `{"html":"<p><strong>hi</strong></p>"}`, r), nil
		default:
			return endpointResponse(http.StatusNotFound, `{"message":"unexpected request"}`, r), nil
		}
	})
	client, err := NewClient(testConfig(config.AuthBasic), WithTransport(transport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	ctx := context.Background()
	defaultEntries, err := client.ListTimeEntries(ctx, nil)
	if err != nil || defaultEntries["_embedded"] == nil || defaultEntries["_embedded"].(map[string]any)["elements"] == nil {
		t.Fatalf("ListTimeEntries(default) = %#v, %v", defaultEntries, err)
	}
	filters := []map[string]any{{"user": map[string]any{"operator": "=", "values": []string{"7"}}}}
	filteredEntries, err := client.ListTimeEntries(ctx, filters, 25, 2)
	if err != nil || filteredEntries["_embedded"] == nil {
		t.Fatalf("ListTimeEntries(filtered) = %#v, %v", filteredEntries, err)
	}
	entry, err := client.GetTimeEntry(ctx, 1)
	if err != nil || entry["spentOn"] != "2026-03-26" {
		t.Fatalf("GetTimeEntry() = %#v, %v", entry, err)
	}
	globalMemberships, err := client.ListMemberships(ctx, nil)
	if err != nil || globalMemberships["_embedded"] == nil {
		t.Fatalf("ListMemberships(global) = %#v, %v", globalMemberships, err)
	}
	projectMemberships, err := client.ListMemberships(ctx, "demo", 25, 2)
	if err != nil || projectMemberships["_embedded"] == nil {
		t.Fatalf("ListMemberships(project) = %#v, %v", projectMemberships, err)
	}
	rendered, err := client.RenderMarkdown(ctx, "**hi**")
	if err != nil || rendered["html"] != "<p><strong>hi</strong></p>" {
		t.Fatalf("RenderMarkdown() = %#v, %v", rendered, err)
	}

	want := []recordedRequest{
		{method: http.MethodGet, path: "/api/v3/time_entries", query: "offset=1&pageSize=50"},
		{method: http.MethodGet, path: "/api/v3/time_entries", query: "filters=%5B%7B%22user%22%3A%7B%22operator%22%3A%22%3D%22%2C%22values%22%3A%5B%227%22%5D%7D%7D%5D&offset=2&pageSize=25"},
		{method: http.MethodGet, path: "/api/v3/time_entries/1"},
		{method: http.MethodGet, path: "/api/v3/memberships", query: "offset=1&pageSize=100"},
		{method: http.MethodGet, path: "/api/v3/memberships", query: "filters=%5B%7B%22project%22%3A%7B%22operator%22%3A%22%3D%22%2C%22values%22%3A%5B%22demo%22%5D%7D%7D%5D&offset=2&pageSize=25"},
		{method: http.MethodPost, path: "/api/v3/render/markdown", body: `{"text":"**hi**"}`},
	}
	if len(requests) != len(want) {
		t.Fatalf("requests = %#v, want %d requests", requests, len(want))
	}
	for i := range want {
		if requests[i] != want[i] {
			t.Errorf("request %d = %#v, want %#v", i, requests[i], want[i])
		}
	}
}

func TestP23EndpointsPropagateAPIError(t *testing.T) {
	calls := []struct {
		name string
		call func(*Client) (map[string]any, error)
	}{
		{name: "list watchers", call: func(c *Client) (map[string]any, error) {
			return c.ListWorkPackageWatchers(context.Background(), 10)
		}},
		{name: "add watcher", call: func(c *Client) (map[string]any, error) {
			return c.AddWorkPackageWatcher(context.Background(), 10, 2)
		}},
		{name: "remove watcher", call: func(c *Client) (map[string]any, error) {
			return c.RemoveWorkPackageWatcher(context.Background(), 10, 2)
		}},
		{name: "list relations", call: func(c *Client) (map[string]any, error) {
			return c.ListWorkPackageRelations(context.Background(), 10)
		}},
		{name: "add relation", call: func(c *Client) (map[string]any, error) {
			return c.AddWorkPackageRelation(context.Background(), 10, 99, "follows")
		}},
		{name: "remove relation", call: func(c *Client) (map[string]any, error) {
			return c.RemoveRelation(context.Background(), 13)
		}},
		{name: "list time entries", call: func(c *Client) (map[string]any, error) {
			return c.ListTimeEntries(context.Background(), nil)
		}},
		{name: "get time entry", call: func(c *Client) (map[string]any, error) {
			return c.GetTimeEntry(context.Background(), 1)
		}},
		{name: "list memberships", call: func(c *Client) (map[string]any, error) {
			return c.ListMemberships(context.Background(), nil)
		}},
		{name: "render markdown", call: func(c *Client) (map[string]any, error) {
			return c.RenderMarkdown(context.Background(), "text")
		}},
	}
	for _, tt := range calls {
		t.Run(tt.name, func(t *testing.T) {
			var requestCount int
			client, err := NewClient(testConfig(config.AuthBasic), WithTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
				requestCount++
				return endpointResponse(http.StatusTooManyRequests, `{"message":"rate limited","errorIdentifier":"urn:rate"}`, r), nil
			})))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(client.Close)
			result, err := tt.call(client)
			if result != nil {
				t.Fatalf("result = %#v, want nil", result)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %T (%v), want *APIError", err, err)
			}
			if apiErr.StatusCode != http.StatusTooManyRequests || apiErr.Message != "rate limited" || apiErr.ErrorIdentifier != "urn:rate" {
				t.Fatalf("APIError = %#v, want status/message/identifier preserved", apiErr)
			}
			if requestCount != 1 {
				t.Fatalf("request count = %d, want 1", requestCount)
			}
		})
	}
}
