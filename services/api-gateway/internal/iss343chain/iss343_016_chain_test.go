// Package iss343chain runs the gateway-to-document boundary test in its own
// process. The api-gateway HTTP suite and the document router both register
// the same default Prometheus collectors, so this test cannot share the
// internal/http test process.
package iss343chain

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/freight-platform/api-gateway/internal/companycontext"
	"github.com/freight-platform/api-gateway/internal/config"
	gatewayhttp "github.com/freight-platform/api-gateway/internal/http"
	"github.com/freight-platform/api-gateway/internal/writeauthorityissuer"
	"github.com/freight-platform/document-service/testrouter"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestISS343_016_GatewayForwardingCannotBypassDocumentDenial(t *testing.T) {
	effects := &testrouter.Effects{}
	downstream := httptest.NewServer(testrouter.FailClosedRouter(effects))
	t.Cleanup(downstream.Close)

	cfg := config.Config{
		AuthEnabled:           false,
		WriteAuthorityEnabled: false,
		MaxRequestBodyBytes:   1 << 20,
		ProxyTimeoutSeconds:   5,
		Services: config.ServiceURLs{
			Identity:        "http://127.0.0.1:8081",
			Company:         "http://127.0.0.1:8082",
			TransportOrder:  "http://127.0.0.1:8083",
			RFX:             "http://127.0.0.1:8084",
			Shipment:        "http://127.0.0.1:8085",
			Document:        downstream.URL,
			BillingRegister: "http://127.0.0.1:8087",
		},
	}

	proxy, err := gatewayhttp.NewProxyHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Write authority stays disabled. The chain is the production entry path
	// for that mode: strip the client grant, apply the auth-disabled operator
	// guard, and forward through the real document proxy to the fail-closed
	// document router.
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
