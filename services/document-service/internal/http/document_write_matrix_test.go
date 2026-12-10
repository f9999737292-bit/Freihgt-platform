package http

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/http/handlers"
	"github.com/freight-platform/shared-go/internalauth"
)

type writeEffects struct {
	postgres  int
	storage   int
	state     int
	events    int
	signature int
}

func (e *writeEffects) total() int {
	return e.postgres + e.storage + e.state + e.events + e.signature
}

func (e *writeEffects) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.postgres++
		e.storage++
		e.state++
		e.events++
		e.signature++
		w.WriteHeader(http.StatusCreated)
	})
}

func TestDocumentWriteMatrixDOCWRITE001To016(t *testing.T) {
	t.Setenv("AUTH_ENABLED", "false")
	effects := &writeEffects{}
	guard := handlers.DenyUnprovenDocumentWrite(internalauth.Config{Token: writeToken, Environment: "test"})
	protected := guard(effects.handler())
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	userID := uuid.NewString()
	documentID := uuid.NewString()
	attachmentID := uuid.NewString()
	uploadID := uuid.NewString()

	deny := func(t *testing.T, method, path string, header map[string]string, status int, message string) {
		t.Helper()
		before := effects.total()
		rec := serveWrite(protected, method, path, header, `{"shipmentId":"`+uuid.NewString()+`"}`)
		assertWriteStatus(t, rec, status, message)
		if effects.total() != before || rec.Code == http.StatusCreated {
			t.Fatalf("denied write effects=%d status=%d", effects.total(), rec.Code)
		}
	}

	t.Run("DOC-WRITE-001", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", nil, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-002", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{"Authorization": "Bearer not-a-jwt"}, http.StatusUnauthorized, "document write credential is not confirmed")
	})
	t.Run("DOC-WRITE-003", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{
			"X-Internal-Service-Token": writeToken,
			"X-Tenant-ID":              uuid.NewString(),
		}, http.StatusForbidden, "document write tenant is not authorized")
	})
	t.Run("DOC-WRITE-004", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{
			"X-Internal-Service-Token": writeToken,
			"X-Company-ID":             uuid.NewString(),
		}, http.StatusForbidden, "document write subject is not authorized")
	})
	t.Run("DOC-WRITE-005", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{"X-Tenant-ID": tenantID}, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-006", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{"X-User-ID": userID}, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-007", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{"X-Company-ID": companyID}, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-008", func(t *testing.T) {
		deny(t, http.MethodPost, "/internal/v1/pod-uploads", map[string]string{
			"X-Internal-Service-Name": "shipment-service",
		}, http.StatusUnauthorized, "document write credential is required")
		deny(t, http.MethodPost, "/internal/v1/pod-uploads", map[string]string{
			"X-Internal-Service-Token": writeToken,
			"X-Internal-Service-Name":  "shipment-service",
		}, http.StatusForbidden, "document write caller is not allowed")
	})
	t.Run("DOC-WRITE-009", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{"X-Auth-Enabled": "false"}, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-010", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents/"+documentID+"/archive", map[string]string{
			"X-Tenant-ID": tenantID,
			"X-User-ID":   userID,
		}, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-011", func(t *testing.T) {
		deny(t, http.MethodPost, "/v1/documents", map[string]string{
			"Authorization": "Bearer eyJhbGciOiJub25lIn0.e30.sig",
			"X-Tenant-ID":   tenantID,
			"X-User-ID":     userID,
			"X-Company-ID":  companyID,
		}, http.StatusUnauthorized, "document write credential is not confirmed")
	})
	t.Run("DOC-WRITE-012", func(t *testing.T) {
		header := map[string]string{"X-Internal-Service-Token": writeToken}
		body := `{"shipmentId":"` + uuid.NewString() + `","idempotencyKey":"pod-repeat"}`
		first := serveWrite(protected, http.MethodPost, "/internal/v1/pod-uploads", header, body)
		second := serveWrite(protected, http.MethodPost, "/internal/v1/pod-uploads", header, body)
		assertWriteStatus(t, first, http.StatusForbidden, "document write authority is unavailable")
		assertWriteStatus(t, second, http.StatusForbidden, "document write authority is unavailable")
		if effects.total() != 0 {
			t.Fatalf("repeated pod effects=%d", effects.total())
		}
	})
	t.Run("DOC-WRITE-013", func(t *testing.T) {
		header := map[string]string{"X-Tenant-ID": tenantID, "X-Company-ID": companyID}
		deny(t, http.MethodPost, "/v1/documents/"+documentID+"/attachments", header, http.StatusUnauthorized, "document write credential is required")
		deny(t, http.MethodPost, "/v1/documents/"+documentID+"/attachments/"+attachmentID+"/finalize", header, http.StatusUnauthorized, "document write credential is required")
		deny(t, http.MethodPut, "/internal/v1/pod-uploads/"+uploadID+"/content", header, http.StatusUnauthorized, "document write credential is required")
	})
	t.Run("DOC-WRITE-014", func(t *testing.T) {
		router := writeRouter(t)
		rec := serveWrite(router, http.MethodPost, "/v1/documents/"+documentID+"/signing-recovery", map[string]string{
			"Authorization":            "Bearer eyJhbGciOiJub25lIn0.e30.sig",
			"X-Internal-Service-Token": writeToken,
			"X-Tenant-ID":              tenantID,
			"X-User-ID":                userID,
		}, `{"signing_session_id":"`+uuid.NewString()+`","expected_version":1}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("DOC-WRITE-015", func(t *testing.T) {
		router := writeRouter(t)
		reads := []struct {
			path   string
			header map[string]string
		}{
			{path: "/v1/shipper/documents", header: map[string]string{"X-Tenant-ID": tenantID}},
			{path: "/v1/carrier/documents", header: map[string]string{"X-Tenant-ID": tenantID}},
			{path: "/v1/documents/" + documentID + "/attachments/" + attachmentID, header: nil},
		}
		for _, read := range reads {
			rec := serveWrite(router, http.MethodGet, read.path, read.header, "")
			if rec.Code >= 200 && rec.Code < 300 {
				t.Fatalf("%s unexpected success %d", read.path, rec.Code)
			}
			if containsWriteDenial(rec.Body.String()) {
				t.Fatalf("%s write guard blocked a read: %s", read.path, rec.Body.String())
			}
		}
	})
	t.Run("DOC-WRITE-016", func(t *testing.T) {
		if effects.total() != 0 {
			t.Fatalf("write effects=%d", effects.total())
		}
	})
}

func containsWriteDenial(body string) bool {
	for _, part := range []string{
		"document write credential",
		"document write authority",
		"document write tenant",
		"document write subject",
		"document write caller",
	} {
		if strings.Contains(body, part) {
			return true
		}
	}
	return false
}
