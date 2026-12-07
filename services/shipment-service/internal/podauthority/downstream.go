package podauthority

import (
	"crypto/ed25519"
	"net/http"
	"strings"

	"github.com/freight-platform/shared-go/writeauthority"
)

func NewIssuerFromPEM(kid, pemText string) (*writeauthority.Issuer, error) {
	kid = strings.TrimSpace(kid)
	pemText = strings.TrimSpace(pemText)
	if kid == "" && pemText == "" {
		return nil, nil
	}
	if kid == "" || pemText == "" {
		return nil, ErrUnavailable
	}
	normalized := strings.ReplaceAll(pemText, `\n`, "\n")
	private, public, err := writeauthority.ParseEd25519PrivatePEM([]byte(normalized))
	if err != nil || len(private) != ed25519.PrivateKeySize || len(public) != ed25519.PublicKeySize {
		return nil, ErrUnavailable
	}
	registry := writeauthority.NewKeyRegistry()
	if err := registry.Register(writeauthority.KeyMaterial{
		KID:        kid,
		Issuer:     writeauthority.IssuerShipment,
		Public:     public,
		Private:    private,
		SigningKey: true,
	}); err != nil {
		return nil, ErrUnavailable
	}
	issuer, err := writeauthority.NewIssuer(writeauthority.IssuerShipment, registry, nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	return issuer, nil
}

// PrepareDownstream sets the grant on the document-service hop.
// X-Internal-Service-Name is not a credential and is removed.
func PrepareDownstream(req *http.Request, internalToken, grant string) {
	if req == nil {
		return
	}
	req.Header.Set(writeauthority.HeaderWriteGrant, grant)
	req.Header.Set("X-Internal-Service-Token", strings.TrimSpace(internalToken))
	req.Header.Del("X-Internal-Service-Name")
}

func HeaderForLog(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for key, values := range h {
		if strings.EqualFold(key, writeauthority.HeaderWriteGrant) || strings.EqualFold(key, "X-Internal-Service-Token") {
			out[key] = "redacted"
			continue
		}
		if len(values) > 0 {
			out[key] = values[0]
		}
	}
	return out
}
