// Package writeauthority implements BINTRANS CP-02B WriteAuthorityGrant.v1.
//
// Cryptography: Ed25519 / JWS alg=EdDSA only. Document-service must verify with
// public keys only. Gateway and shipment-service use separate issuer identities
// and keypairs. ERP integration JWTs must never be accepted as write grants.
//
// Replay: this package exposes jti and request_binding_hash. Persistent spend
// ledger and business idempotency are Agent B responsibilities (B1).
package writeauthority
