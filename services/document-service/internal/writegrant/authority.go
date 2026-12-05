package writegrant

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/platform/respond"
	"github.com/freight-platform/shared-go/writeauthority"
)

const maxBodyBytes = 10 << 20

// Authority is verify-only. It never holds a private key.
type Authority struct {
	verifier       *writeauthority.Verifier
	pool           *pgxpool.Pool
	enforceRuntime bool
}

func Load(pool *pgxpool.Pool) (*Authority, error) {
	gatewayKID := strings.TrimSpace(os.Getenv("WRITE_AUTHORITY_GATEWAY_KID"))
	gatewayPEM := normalizePEM(os.Getenv("WRITE_AUTHORITY_GATEWAY_PUBLIC_KEY_PEM"))
	shipmentKID := strings.TrimSpace(os.Getenv("WRITE_AUTHORITY_SHIPMENT_KID"))
	shipmentPEM := normalizePEM(os.Getenv("WRITE_AUTHORITY_SHIPMENT_PUBLIC_KEY_PEM"))
	if gatewayKID == "" && gatewayPEM == "" && shipmentKID == "" && shipmentPEM == "" {
		return nil, nil
	}
	if gatewayKID == "" || gatewayPEM == "" || shipmentKID == "" || shipmentPEM == "" {
		return nil, apperrors.Internal("write authority public keys are incomplete", nil)
	}
	registry := writeauthority.NewKeyRegistry()
	if err := registerPublic(registry, gatewayKID, writeauthority.IssuerGateway, gatewayPEM); err != nil {
		return nil, err
	}
	if err := registerPublic(registry, shipmentKID, writeauthority.IssuerShipment, shipmentPEM); err != nil {
		return nil, err
	}
	verifier, err := writeauthority.NewVerifier(registry, nil)
	if err != nil {
		return nil, err
	}
	return &Authority{verifier: verifier, pool: pool, enforceRuntime: true}, nil
}

func NewForTest(verifier *writeauthority.Verifier, pool *pgxpool.Pool) *Authority {
	return &Authority{verifier: verifier, pool: pool}
}

func registerPublic(registry *writeauthority.KeyRegistry, kid, issuer, pemText string) error {
	if strings.Contains(pemText, "PRIVATE KEY") {
		return apperrors.Internal("write authority private key is not accepted", nil)
	}
	pub, err := writeauthority.ParseEd25519PublicPEM([]byte(pemText))
	if err != nil {
		return apperrors.Internal("write authority public key is invalid", nil)
	}
	return registry.Register(writeauthority.KeyMaterial{
		KID:      kid,
		Issuer:   issuer,
		Public:   pub,
		Disabled: false,
	})
}

func normalizePEM(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" || strings.Contains(text, "\n") {
		return text
	}
	return strings.ReplaceAll(text, `\n`, "\n")
}

// Require verifies one operation and passes the accepted claims through context.
// It does not call next when the grant, schema lookup, or request binding fails.
func (a *Authority) Require(op writeauthority.Operation) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a == nil || a.verifier == nil {
				respond.Error(w, apperrors.Forbidden("document write authority is unavailable"))
				return
			}
			if a.enforceRuntime && a.pool == nil {
				respond.Error(w, apperrors.Forbidden("document write authority is unavailable"))
				return
			}
			token := strings.TrimSpace(r.Header.Get(writeauthority.HeaderWriteGrant))
			if token == "" {
				respond.Error(w, apperrors.Unauthorized("document write credential is required"))
				return
			}
			claims, err := a.verifier.Verify(token)
			if err != nil {
				respond.Error(w, denyVerify(err))
				return
			}
			if claims.Operation != op {
				respond.Error(w, apperrors.Forbidden("document write operation is not authorized"))
				return
			}
			if err := bindIdentity(claims, r); err != nil {
				respond.Error(w, err)
				return
			}
			if err := bindResource(op, claims, r); err != nil {
				respond.Error(w, err)
				return
			}
			body, err := readLimited(r.Body, maxBodyBytes)
			if err != nil {
				respond.Error(w, err)
				return
			}
			idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
			if requiresIdempotency(op) && idempotencyKey == "" {
				respond.Error(w, apperrors.Validation("idempotency key is required", map[string]any{"field": "Idempotency-Key"}))
				return
			}
			hash, err := requestHash(op, r, body, idempotencyKey)
			if err != nil {
				respond.Error(w, apperrors.Validation("request binding is invalid", nil))
				return
			}
			if !strings.EqualFold(hash, claims.RequestBindingHash) {
				respond.Error(w, apperrors.Forbidden("document write request binding does not match"))
				return
			}
			if isByteOperation(op) {
				if err := bindActualBytes(claims, body); err != nil {
					respond.Error(w, err)
					return
				}
			}
			replay, err := AlreadySpent(r.Context(), a.pool, claims)
			if err != nil {
				if errors.Is(err, ErrConflict) {
					respond.Error(w, apperrors.Conflict("write grant request binding conflict", nil))
					return
				}
				respond.Error(w, apperrors.Forbidden("document write authority is unavailable"))
				return
			}
			verified := Verified{Claims: claims, IdempotencyKey: idempotencyKey, Replay: replay}
			r.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(w, r.WithContext(WithVerified(r.Context(), verified)))
		})
	}
}

func denyVerify(err error) error {
	if err == nil {
		return apperrors.Forbidden("document write authority is unavailable")
	}
	text := err.Error()
	switch {
	case strings.Contains(text, writeauthority.ErrExpired.Error()),
		strings.Contains(text, writeauthority.ErrNotYetValid.Error()),
		strings.Contains(text, writeauthority.ErrInvalidSignature.Error()),
		strings.Contains(text, writeauthority.ErrInvalidAudience.Error()),
		strings.Contains(text, writeauthority.ErrUnknownKey.Error()),
		strings.Contains(text, writeauthority.ErrKeyIssuerMismatch.Error()),
		strings.Contains(text, writeauthority.ErrUnknownIssuer.Error()),
		strings.Contains(text, writeauthority.ErrOperationNotAllowed.Error()),
		strings.Contains(text, writeauthority.ErrInvalidAlgorithm.Error()):
		return apperrors.Forbidden("document write grant is not accepted")
	default:
		return apperrors.Forbidden("document write grant is not accepted")
	}
}

func bindIdentity(claims writeauthority.GrantClaims, r *http.Request) error {
	switch claims.Issuer {
	case writeauthority.IssuerGateway:
		if claims.ActKind != writeauthority.ActKindUser || claims.ActService != writeauthority.ActServiceGateway {
			return apperrors.Forbidden("document write caller is not allowed")
		}
	case writeauthority.IssuerShipment:
		if claims.ActKind != writeauthority.ActKindService || claims.ActService != writeauthority.ActServiceShipment {
			return apperrors.Forbidden("document write caller is not allowed")
		}
	default:
		return apperrors.Forbidden("document write caller is not allowed")
	}
	if mismatch(r.Header.Get("X-Tenant-ID"), claims.TenantID) ||
		mismatch(r.Header.Get("X-Company-ID"), claims.CompanyID) ||
		mismatch(r.Header.Get("X-User-ID"), claims.Subject) ||
		mismatch(r.Header.Get("X-Internal-Service-Name"), claims.ActService) {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	return nil
}

func mismatch(header, claim string) bool {
	header = strings.TrimSpace(header)
	return header != "" && header != strings.TrimSpace(claim)
}

func bindResource(op writeauthority.Operation, claims writeauthority.GrantClaims, r *http.Request) error {
	documentID := strings.TrimSpace(chi.URLParam(r, "id"))
	attachmentID := strings.TrimSpace(chi.URLParam(r, "attachmentId"))
	uploadID := strings.TrimSpace(chi.URLParam(r, "uploadId"))
	resourceID := ""
	if claims.ResourceID != nil {
		resourceID = strings.TrimSpace(*claims.ResourceID)
	}
	switch op {
	case writeauthority.OpDocumentCreate:
		if resourceID != "" {
			return apperrors.Forbidden("document write resource is not authorized")
		}
		if Pin(claims, writeauthority.PinRelatedEntityType) != "SHIPMENT" || Pin(claims, writeauthority.PinRelatedEntityID) == "" {
			return apperrors.Forbidden("document write resource is not authorized")
		}
		if Pin(claims, writeauthority.PinOwnerCompanyID) != claims.CompanyID {
			return apperrors.Forbidden("document write subject is not authorized")
		}
	case writeauthority.OpDocumentAttachmentFinalize:
		if documentID == "" || documentID != resourceID || documentID != Pin(claims, writeauthority.PinDocumentID) {
			return apperrors.Forbidden("document write resource is not authorized")
		}
		if attachmentID == "" || attachmentID != Pin(claims, writeauthority.PinAttachmentID) {
			return apperrors.Forbidden("document write resource is not authorized")
		}
	case writeauthority.OpDocumentAttachmentCreate, writeauthority.OpDocumentFileUpload,
		writeauthority.OpDocumentReadyForSigning, writeauthority.OpDocumentCancel, writeauthority.OpDocumentArchive:
		if documentID == "" || documentID != resourceID {
			return apperrors.Forbidden("document write resource is not authorized")
		}
		if pin := Pin(claims, writeauthority.PinDocumentID); pin != "" && pin != documentID {
			return apperrors.Forbidden("document write resource is not authorized")
		}
	case writeauthority.OpPODActionIntent, writeauthority.OpPODActionContent, writeauthority.OpPODActionComplete:
		if err := requirePODPins(claims); err != nil {
			return err
		}
		if resourceID == "" || resourceID != Pin(claims, writeauthority.PinExecutionActionID) {
			return apperrors.Forbidden("document write resource is not authorized")
		}
		if op != writeauthority.OpPODActionIntent {
			if uploadID == "" || uploadID != Pin(claims, writeauthority.PinUploadIntentID) {
				return apperrors.Forbidden("document write resource is not authorized")
			}
		}
	default:
		return apperrors.Forbidden("document write operation is not authorized")
	}
	return nil
}

func requirePODPins(claims writeauthority.GrantClaims) error {
	required := []string{
		writeauthority.PinShipmentID,
		writeauthority.PinShipmentTenantID,
		writeauthority.PinOperatingTenantID,
		writeauthority.PinDocumentTenantID,
		writeauthority.PinSourceCarrierCompanyID,
		writeauthority.PinOperatingCarrierCompanyID,
		writeauthority.PinExecutionID,
		writeauthority.PinExecutionActionID,
		writeauthority.PinExecutionStopID,
		writeauthority.PinCargoID,
		writeauthority.PinDriverID,
		writeauthority.PinVehicleID,
		writeauthority.PinActionVersion,
		writeauthority.PinRevisionID,
		writeauthority.PinRelationshipHeadID,
		writeauthority.PinRelationshipVersionID,
	}
	for _, key := range required {
		if strings.TrimSpace(Pin(claims, key)) == "" {
			return apperrors.Forbidden("document write resource is not authorized")
		}
	}
	if Pin(claims, writeauthority.PinDocumentTenantID) != claims.TenantID ||
		Pin(claims, writeauthority.PinOperatingTenantID) != claims.TenantID {
		return apperrors.Forbidden("document write resource is not authorized")
	}
	if Pin(claims, writeauthority.PinShipmentTenantID) == "" {
		return apperrors.Forbidden("document write resource is not authorized")
	}
	if Pin(claims, writeauthority.PinOperatingCarrierCompanyID) != claims.CompanyID {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	return nil
}

func requestHash(op writeauthority.Operation, r *http.Request, body []byte, idempotencyKey string) (string, error) {
	raw := body
	var size *int64
	sum := ""
	mime := ""
	uploadID := ""
	if isByteOperation(op) {
		raw = []byte("{}")
		n := int64(len(body))
		size = &n
		digest := sha256.Sum256(body)
		sum = hex.EncodeToString(digest[:])
		mime = strings.TrimSpace(r.Header.Get("Content-Type"))
	}
	if op == writeauthority.OpPODActionContent || op == writeauthority.OpPODActionComplete {
		uploadID = strings.TrimSpace(chi.URLParam(r, "uploadId"))
	}
	return writeauthority.HashRawBody(r.Method, r.URL.Path, idempotencyKey, raw, sum, size, uploadID, mime)
}

func bindActualBytes(claims writeauthority.GrantClaims, body []byte) error {
	expected := Pin(claims, writeauthority.PinContentSHA256)
	if expected == "" {
		return apperrors.Validation("content checksum is required", map[string]any{"field": "content_sha256"})
	}
	if err := writeauthority.VerifyContentChecksum(body, expected); err != nil {
		return apperrors.Validation("actual file checksum does not match", map[string]any{"field": "content_sha256"})
	}
	sizeText := Pin(claims, writeauthority.PinByteSize)
	if sizeText == "" {
		return apperrors.Validation("content size is required", map[string]any{"field": "byte_size"})
	}
	if sizeText != itoa(len(body)) {
		return apperrors.Validation("actual file size does not match", map[string]any{"field": "byte_size"})
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 12)
	for n > 0 {
		digits = append(digits, byte('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

func readLimited(body io.Reader, limit int64) ([]byte, error) {
	if body == nil {
		return []byte{}, nil
	}
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, apperrors.Validation("request body is invalid", nil)
	}
	if int64(len(data)) > limit {
		return nil, apperrors.Validation("request body is too large", nil)
	}
	return data, nil
}

func requiresIdempotency(op writeauthority.Operation) bool {
	switch op {
	case writeauthority.OpDocumentCreate, writeauthority.OpPODActionIntent, writeauthority.OpPODActionComplete:
		return true
	default:
		return false
	}
}

func isByteOperation(op writeauthority.Operation) bool {
	return op == writeauthority.OpDocumentAttachmentCreate || op == writeauthority.OpPODActionContent
}
