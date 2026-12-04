package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/freight-platform/api-gateway/internal/writeauthorityissuer"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestGatewayEntryStripsClientWriteGrant(t *testing.T) {
	h := writeauthorityissuer.ClientGrantStripMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
			t.Fatal("gateway entry must strip client write grant before routing")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/shipments", nil)
	req.Header.Set(writeauthority.HeaderWriteGrant, "client-forged")
	req.Header.Add("x-bintrans-write-grant", "duplicate")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("got %d", rr.Code)
	}
}
