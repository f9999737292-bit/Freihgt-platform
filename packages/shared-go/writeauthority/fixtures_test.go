package writeauthority

import (
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/google/uuid"
)

type testKeys struct {
	registry *KeyRegistry
	pub      ed25519.PublicKey
	priv     ed25519.PrivateKey
	kid      string
}

func newGatewayTestKeys(t *testing.T) testKeys {
	t.Helper()
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	reg := NewKeyRegistry()
	kid := "gw-test-1"
	if err := reg.Register(KeyMaterial{
		KID: kid, Issuer: IssuerGateway, Public: pub, Private: priv, SigningKey: true,
	}); err != nil {
		t.Fatal(err)
	}
	return testKeys{registry: reg, pub: pub, priv: priv, kid: kid}
}

func newShipmentTestKeys(t *testing.T) testKeys {
	t.Helper()
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	reg := NewKeyRegistry()
	kid := "sh-test-1"
	if err := reg.Register(KeyMaterial{
		KID: kid, Issuer: IssuerShipment, Public: pub, Private: priv, SigningKey: true,
	}); err != nil {
		t.Fatal(err)
	}
	return testKeys{registry: reg, pub: pub, priv: priv, kid: kid}
}

func verifyOnlyRegistry(t *testing.T, src testKeys, issuer string) *KeyRegistry {
	t.Helper()
	reg := NewKeyRegistry()
	if err := reg.Register(KeyMaterial{
		KID: src.kid, Issuer: issuer, Public: src.pub, SigningKey: false,
	}); err != nil {
		t.Fatal(err)
	}
	return reg
}

func sampleCreateInput(rbh string) IssueInput {
	company := uuid.NewString()
	return IssueInput{
		Subject:    uuid.NewString(),
		ActKind:    ActKindUser,
		ActService: ActServiceGateway,
		TenantID:   uuid.NewString(),
		CompanyID:  company,
		Operation:  OpDocumentCreate,
		ResourceType: ResourceParentResource,
		ResourceBinding: map[string]any{
			PinRelatedEntityType: "SHIPMENT",
			PinRelatedEntityID:   uuid.NewString(),
			PinOwnerCompanyID:    company,
		},
		RequestBindingHash: rbh,
		TTL:                MaxTTL,
	}
}

func mustHash(t *testing.T, method, path, idem string, body []byte) string {
	t.Helper()
	h, err := HashRawBody(method, path, idem, body, "", nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func fixedNow() time.Time {
	return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
}
