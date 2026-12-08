package http_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/freight-platform/api-gateway/internal/companycontext"
	gatewayhttp "github.com/freight-platform/api-gateway/internal/http"
	"github.com/freight-platform/api-gateway/internal/writeauthorityissuer"
	"github.com/freight-platform/document-service/testrouter"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestISS343_016_GatewayForwardingCannotBypassDocumentDenial(t *testing.T) {
	effects := &testrouter.Effects{}
	downstream := httptest.NewServer(testrouter.FailClosedRouter(effects))
	t.Cleanup(downstream.Close)

	cfg := testConfig()
	cfg.AuthEnabled = false
	cfg.WriteAuthorityEnabled = false
	cfg.MaxRequestBodyBytes = 1 << 20
	cfg.Services.Document = downstream.URL

	proxy, err := gatewayhttp.NewProxyHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// The full gateway router and the document router both register the same
	// default Prometheus collectors. This chain uses the production entry
	// middleware that applies when write authority is disabled: client grant
	// stripping, the auth-disabled operator guard, and the real document proxy.
	guard := companycontext.NewEnforcer(cfg).RequireOperatorShipmentRead(proxy)
	gateway := writeauthorityissuer.ClientGrantStripMiddleware(guard)

	body := `{"shipmentId":"11111111-1111-1111-1111-111111111111"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(writeauthority.HeaderWriteGrant, "forged-client-grant")
	rec := httptest.NewRecorder()
	gateway.ServeHTTP(rec, req)

	response, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnauthorized || !strings.Contains(string(response), "document write credential is required") {
		t.Fatalf("ISS343-016 status=%d body=%s", rec.Code, response)
	}
	if effects.Requests != 1 || effects.Path != "/v1/documents" {
		t.Fatalf("ISS343-016 forwarding requests=%d path=%s", effects.Requests, effects.Path)
	}
	if effects.GrantHeader != "" {
		t.Fatalf("ISS343-016 client grant reached document-service: %q", effects.GrantHeader)
	}
	if effects.Mutations != 0 {
		t.Fatalf("ISS343-016 repository mutations=%d", effects.Mutations)
	}
}
