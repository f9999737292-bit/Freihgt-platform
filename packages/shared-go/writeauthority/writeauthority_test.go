package writeauthority

import (
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestA1_001_ValidEd25519Grant(t *testing.T) {
	keys := newGatewayTestKeys(t)
	clock := FixedClock(fixedNow())
	issuer, err := NewIssuer(IssuerGateway, keys.registry, clock)
	if err != nil {
		t.Fatal(err)
	}
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem-1", []byte(`{"related_entity_type":"SHIPMENT"}`))
	token, claims, err := issuer.Issue(sampleCreateInput(rbh))
	if err != nil {
		t.Fatal(err)
	}
	ver, err := NewVerifier(verifyOnlyRegistry(t, keys, IssuerGateway), clock)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ver.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if got.JWTID != claims.JWTID || got.Operation != OpDocumentCreate {
		t.Fatalf("claims mismatch: %+v", got)
	}
}

func TestA1_002_UnknownIssuer(t *testing.T) {
	_, err := NewIssuer("bintrans/evil", NewKeyRegistry(), SystemClock())
	if err != ErrUnknownIssuer {
		t.Fatalf("got %v", err)
	}
}

func TestA1_003_WrongAudience(t *testing.T) {
	keys := newGatewayTestKeys(t)
	clock := FixedClock(fixedNow())
	issuer, _ := NewIssuer(IssuerGateway, keys.registry, clock)
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem-1", []byte(`{}`))
	in := sampleCreateInput(rbh)
	token, _, err := issuer.Issue(in)
	if err != nil {
		t.Fatal(err)
	}
	// Tamper audience by resigning with wrong aud using raw jwt
	parts := strings.Split(token, ".")
	_ = parts
	key, _ := keys.registry.SigningKey(IssuerGateway)
	bad := jwt.MapClaims{
		"iss": IssuerGateway, "aud": "wrong", "kid": key.KID, "sub": in.Subject,
		"act_kind": ActKindUser, "act_service": ActServiceGateway,
		"tenant_id": in.TenantID, "company_id": in.CompanyID,
		"operation": string(OpDocumentCreate), "resource_type": string(ResourceParentResource),
		"resource_id": nil, "resource_binding": in.ResourceBinding,
		"iat": fixedNow().Unix(), "exp": fixedNow().Add(MaxTTL).Unix(),
		"jti": uuid.NewString(), "request_binding_hash": rbh,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, bad)
	tok.Header["kid"] = key.KID
	tok.Header["typ"] = TokenType
	signed, err := tok.SignedString(key.Private)
	if err != nil {
		t.Fatal(err)
	}
	ver, _ := NewVerifier(verifyOnlyRegistry(t, keys, IssuerGateway), clock)
	_, err = ver.Verify(signed)
	if err == nil {
		t.Fatal("expected audience error")
	}
}

func TestA1_004_UnknownKid(t *testing.T) {
	keys := newGatewayTestKeys(t)
	clock := FixedClock(fixedNow())
	issuer, _ := NewIssuer(IssuerGateway, keys.registry, clock)
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem-1", []byte(`{}`))
	token, _, err := issuer.Issue(sampleCreateInput(rbh))
	if err != nil {
		t.Fatal(err)
	}
	empty := NewKeyRegistry()
	otherPub, _, _ := GenerateKeyPair()
	_ = empty.Register(KeyMaterial{KID: "other", Issuer: IssuerGateway, Public: otherPub})
	ver, _ := NewVerifier(empty, clock)
	_, err = ver.Verify(token)
	if err == nil {
		t.Fatal("expected unknown kid")
	}
}

func TestA1_005_BadSignature(t *testing.T) {
	keys := newGatewayTestKeys(t)
	clock := FixedClock(fixedNow())
	issuer, _ := NewIssuer(IssuerGateway, keys.registry, clock)
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem-1", []byte(`{}`))
	token, _, _ := issuer.Issue(sampleCreateInput(rbh))
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token format")
	}
	sig := []byte(parts[2])
	sig[0] ^= 0x01
	parts[2] = string(sig)
	tampered := strings.Join(parts, ".")
	ver, _ := NewVerifier(verifyOnlyRegistry(t, keys, IssuerGateway), clock)
	_, err := ver.Verify(tampered)
	if err == nil {
		t.Fatal("expected bad signature")
	}
}

func TestA1_006_AlgorithmConfusion(t *testing.T) {
	keys := newGatewayTestKeys(t)
	clock := FixedClock(fixedNow())
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem-1", []byte(`{}`))
	in := sampleCreateInput(rbh)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": IssuerGateway, "aud": Audience, "kid": keys.kid, "sub": in.Subject,
		"act_kind": ActKindUser, "act_service": ActServiceGateway,
		"tenant_id": in.TenantID, "company_id": in.CompanyID,
		"operation": string(OpDocumentCreate), "resource_type": string(ResourceParentResource),
		"resource_binding": in.ResourceBinding, "iat": fixedNow().Unix(), "exp": fixedNow().Add(MaxTTL).Unix(),
		"jti": uuid.NewString(), "request_binding_hash": rbh,
	})
	tok.Header["kid"] = keys.kid
	tok.Header["typ"] = TokenType
	signed, err := tok.SignedString([]byte("not-a-real-hmac-secret-value-32b!!"))
	if err != nil {
		t.Fatal(err)
	}
	ver, _ := NewVerifier(verifyOnlyRegistry(t, keys, IssuerGateway), clock)
	_, err = ver.Verify(signed)
	if err == nil {
		t.Fatal("expected alg confusion reject")
	}
}

func TestA1_007_008_009_ExpiryAndTTLAndSkew(t *testing.T) {
	keys := newGatewayTestKeys(t)
	start := fixedNow()
	issuer, _ := NewIssuer(IssuerGateway, keys.registry, FixedClock(start))
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem-1", []byte(`{}`))
	in := sampleCreateInput(rbh)
	in.TTL = 90 * time.Second
	if _, _, err := issuer.Issue(in); err != ErrTTLExceeded {
		t.Fatalf("expected TTL exceeded, got %v", err)
	}
	in.TTL = MaxTTL
	token, _, err := issuer.Issue(in)
	if err != nil {
		t.Fatal(err)
	}
	verExpired, _ := NewVerifier(verifyOnlyRegistry(t, keys, IssuerGateway), FixedClock(start.Add(MaxTTL+6*time.Second)))
	if _, err := verExpired.Verify(token); err != ErrExpired {
		t.Fatalf("expected expired, got %v", err)
	}
	verSkewOK, _ := NewVerifier(verifyOnlyRegistry(t, keys, IssuerGateway), FixedClock(start.Add(MaxTTL+4*time.Second)))
	if _, err := verSkewOK.Verify(token); err != nil {
		t.Fatalf("skew should allow: %v", err)
	}
}

func TestA1_010_011_CrossMintDenied(t *testing.T) {
	gw := newGatewayTestKeys(t)
	sh := newShipmentTestKeys(t)
	clock := FixedClock(fixedNow())
	gwIssuer, _ := NewIssuer(IssuerGateway, gw.registry, clock)
	shIssuer, _ := NewIssuer(IssuerShipment, sh.registry, clock)
	rbh := mustHash(t, "POST", "/internal/v1/pod-action-evidence/upload-intents", "idem", []byte(`{}`))
	_, _, err := gwIssuer.Issue(IssueInput{
		Subject: uuid.NewString(), ActKind: ActKindService, ActService: ActServiceGateway,
		TenantID: uuid.NewString(), CompanyID: uuid.NewString(), Operation: OpPODActionIntent,
		ResourceType: ResourceExecutionAction, ResourceBinding: map[string]any{}, RequestBindingHash: rbh,
	})
	if err == nil {
		t.Fatal("gateway must not mint POD")
	}
	company := uuid.NewString()
	rbh2 := mustHash(t, "POST", "/api/v1/documents", "idem", []byte(`{}`))
	_, _, err = shIssuer.Issue(IssueInput{
		Subject: uuid.NewString(), ActKind: ActKindUser, ActService: ActServiceShipment,
		TenantID: uuid.NewString(), CompanyID: company, Operation: OpDocumentCreate,
		ResourceType: ResourceParentResource,
		ResourceBinding: map[string]any{
			PinRelatedEntityType: "SHIPMENT", PinRelatedEntityID: uuid.NewString(), PinOwnerCompanyID: company,
		},
		RequestBindingHash: rbh2,
	})
	if err == nil {
		t.Fatal("shipment must not mint document")
	}
}

func TestA1_018_019_DuplicateKeysAndCanonicalization(t *testing.T) {
	_, err := CanonicalJSON([]byte(`{"a":1,"a":2}`))
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate key error, got %v", err)
	}
	c1, err := CanonicalJSON([]byte(`{"b":1,"a":2}`))
	if err != nil {
		t.Fatal(err)
	}
	c2, err := CanonicalJSON([]byte(`{"a":2,"b":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(c1) != string(c2) || string(c1) != `{"a":2,"b":1}` {
		t.Fatalf("canonical mismatch %s %s", c1, c2)
	}
	_, err = CanonicalJSON([]byte(`{"a":1} trailing`))
	if err != ErrTrailingJSON {
		t.Fatalf("expected trailing, got %v", err)
	}
	h1 := mustHash(t, "POST", "/api/v1/documents/x", "k", []byte(`{"z":1,"a":2}`))
	h2 := mustHash(t, "POST", "/api/v1/documents/x", "k", []byte(`{"a":2,"z":1}`))
	if h1 != h2 {
		t.Fatal("semantically equal bodies must hash equal")
	}
	h3 := mustHash(t, "POST", "/api/v1/documents/y", "k", []byte(`{"a":2,"z":1}`))
	if h1 == h3 {
		t.Fatal("different paths must not collide")
	}
}

func TestA1_020_021_ChecksumAndIdempotency(t *testing.T) {
	size := int64(4)
	h1, err := HashRawBody("PUT", "/upload/1", "idem", []byte(`{}`), "aabb", &size, "up-1", "application/pdf")
	if err != nil {
		t.Fatal(err)
	}
	h2, err := HashRawBody("PUT", "/upload/1", "idem-other", []byte(`{}`), "aabb", &size, "up-1", "application/pdf")
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("idempotency key must affect hash")
	}
	if err := VerifyContentChecksum([]byte("data"), "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err == nil {
		t.Fatal("expected checksum mismatch")
	}
}

func TestA1_022_025_026_MissingKeysAndVerifyOnly(t *testing.T) {
	if _, err := NewVerifier(nil, SystemClock()); err != ErrMissingVerifyKey {
		t.Fatalf("got %v", err)
	}
	keys := newGatewayTestKeys(t)
	clock := FixedClock(fixedNow())
	issuer, _ := NewIssuer(IssuerGateway, keys.registry, clock)
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem", []byte(`{}`))
	token, _, _ := issuer.Issue(sampleCreateInput(rbh))
	pubOnly := verifyOnlyRegistry(t, keys, IssuerGateway)
	if _, err := pubOnly.SigningKey(IssuerGateway); err != ErrMissingSigningKey {
		t.Fatalf("verify-only must not sign: %v", err)
	}
	ver, err := NewVerifier(pubOnly, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ver.Verify(token); err != nil {
		t.Fatal(err)
	}
	emptyIssuer, _ := NewIssuer(IssuerGateway, NewKeyRegistry(), clock)
	if _, _, err := emptyIssuer.Issue(sampleCreateInput(rbh)); err != ErrMissingSigningKey {
		t.Fatalf("expected missing signing key, got %v", err)
	}
}

func TestA1_023_KeyRotation(t *testing.T) {
	pub1, priv1, _ := GenerateKeyPair()
	pub2, priv2, _ := GenerateKeyPair()
	reg := NewKeyRegistry()
	_ = reg.Register(KeyMaterial{KID: "k1", Issuer: IssuerGateway, Public: pub1, Private: priv1, SigningKey: true})
	clock := FixedClock(fixedNow())
	issuer, _ := NewIssuer(IssuerGateway, reg, clock)
	rbh := mustHash(t, "POST", "/api/v1/documents", "idem", []byte(`{}`))
	tok1, _, _ := issuer.Issue(sampleCreateInput(rbh))
	_ = reg.Register(KeyMaterial{KID: "k2", Issuer: IssuerGateway, Public: pub2, Private: priv2, SigningKey: true})
	tok2, claims2, _ := issuer.Issue(sampleCreateInput(rbh))
	if claims2.KeyID != "k2" {
		t.Fatalf("expected new kid, got %s", claims2.KeyID)
	}
	ver, _ := NewVerifier(reg, clock)
	if _, err := ver.Verify(tok1); err != nil {
		t.Fatalf("old kid must still verify during rotation: %v", err)
	}
	if _, err := ver.Verify(tok2); err != nil {
		t.Fatal(err)
	}
	_ = pub1
	_ = ed25519.PublicKey(nil)
}
