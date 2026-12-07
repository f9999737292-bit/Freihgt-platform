package http

import (
	"net/http"
	"strings"

	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shipment-service/internal/http/handlers"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/go-chi/chi/v5"
)

// WithPODAuthority mounts the internal read-only shipment proof routes.
// Grant minting is in-process and is not exposed here.
func WithPODAuthority(next http.Handler, internalToken string, svc *podauthority.Service) http.Handler {
	handler := handlers.NewPODAuthorityHandler(svc)
	r := chi.NewRouter()
	r.Use(internalauth.Config{Token: internalToken}.Middleware)
	r.Get("/internal/v1/shipments/{shipmentId}/resource-authority", handler.Parent)
	r.Post("/internal/v1/pod-authority/proofs", handler.Proof)
	r.Handle("/internal/v1/pod-uploads", http.HandlerFunc(handlers.LegacyPODClosed))
	r.Handle("/internal/v1/pod-uploads/*", http.HandlerFunc(handlers.LegacyPODClosed))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if podAuthorityPath(req.URL.Path) {
			r.ServeHTTP(w, req)
			return
		}
		if next != nil {
			next.ServeHTTP(w, req)
		}
	})
}

func podAuthorityPath(path string) bool {
	if path == "/internal/v1/pod-authority/proofs" || strings.HasPrefix(path, "/internal/v1/pod-uploads") {
		return true
	}
	return strings.HasPrefix(path, "/internal/v1/shipments/") && strings.HasSuffix(path, "/resource-authority")
}
