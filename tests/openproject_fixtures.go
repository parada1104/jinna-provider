package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/parada1104/jinna-provider/internal/config"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

// These fixtures intentionally use only documented OpenProject APIv3 shapes.
// They are shared by transport, form, and schema tests so each contract shape
// remains deterministic and does not require an OpenProject instance.
const (
	fixtureHALUser = `{"_type":"User","id":7,"name":"Fixture User","_links":{"self":{"href":"/api/v3/users/7"},"showUser":{"href":"/users/7"}},"customRole":"kept"}`

	fixtureCollection = `{"_type":"Collection","total":1,"count":1,"pageSize":50,"offset":1,"_embedded":{"elements":[{"id":42,"subject":"Fixture work package","customField42":"custom-value","unknownNested":{"kept":true},"_links":{"self":{"href":"/api/v3/work_packages/42"}}}]},"unknownCollectionField":"kept"}`

	fixtureWorkPackage = `{"_type":"WorkPackage","id":42,"subject":"Fixture work package","lockVersion":4,"customField42":"custom-value","unknownField":{"kept":true},"_links":{"self":{"href":"/api/v3/work_packages/42"},"status":{"href":"/api/v3/statuses/1"}}}`

	fixtureEmptyBody = ``

	fixtureAPIError = `{"_type":"Error","message":"fixture request rejected","errorIdentifier":"urn:openproject-org:api:v3:errors:Fixture","unknownErrorField":"kept"}`

	fixtureValidationError = `{"_type":"Form","_embedded":{"payload":{"subject":"invalid"},"validationErrors":{"subject":{"message":"must not be blank","unknownValidationField":"kept"}}}}`

	fixtureCreateFormBootstrap = `{"_type":"Form","_embedded":{"payload":{"_links":{"template":{"href":"/api/v3/work_packages/form"}},"customField42":"server-default","unknownPayloadField":"kept"},"validationErrors":{"subject":{},"type":{},"project":{}}}}`

	fixtureCreateFormValidated = `{"_type":"Form","_links":{"commit":{"href":"/api/v3/custom/commit/work-package-99","method":"post"}},"_embedded":{"payload":{"subject":"Fixture subject","description":{"format":"markdown","raw":"Fixture description"},"_links":{"type":{"href":"/api/v3/types/2"},"project":{"href":"/api/v3/projects/demo"}},"customField42":"server-default","unknownPayloadField":"kept"},"validationErrors":{}}}`

	fixtureCreateCommit = `{"_type":"WorkPackage","id":99,"subject":"Fixture subject","lockVersion":1,"customField42":"server-default","unknownResultField":true}`

	fixtureUpdateForm = `{"_type":"Form","_links":{"commit":{"href":"/api/v3/custom/commit/work-package-42","method":"patch"}},"_embedded":{"payload":{"lockVersion":4,"subject":"Updated fixture subject","_links":{"status":{"href":"/api/v3/statuses/9"}},"unknownPayloadField":"kept"},"validationErrors":{}}}`

	fixtureUpdateCommit = `{"_type":"WorkPackage","id":42,"subject":"Updated fixture subject","lockVersion":5,"unknownResultField":true}`
)

func fixtureServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(handler)
}

func fixtureClient(t *testing.T, baseURL string, auth config.AuthMode) *openproject.Client {
	t.Helper()
	cfg, err := config.New(baseURL, "fixture-token", auth)
	if err != nil {
		t.Fatalf("fixture config: %v", err)
	}
	client, err := openproject.NewClient(cfg)
	if err != nil {
		t.Fatalf("fixture client: %v", err)
	}
	t.Cleanup(client.Close)
	return client
}
