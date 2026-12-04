# Agent C integration guide (from A1)

1. Import `github.com/freight-platform/shared-go/writeauthority`.
2. Build a **signing** `KeyRegistry` with a dedicated Ed25519 keypair for `iss=bintrans/shipment-service` (separate from gateway).
3. `NewIssuer(IssuerShipment, registry, clock)` — only `pod.action.intent|content|complete`.
4. Embed all R1 POD pins in `resource_binding` (tenant vocabulary must not collapse).
5. Expose shipment resource proof for gateway create-parent checks (replace A1 `UnavailableAuthority`).
6. Do not mint document.* operations.
7. Legacy `/internal/v1/pod-uploads` stays closed; use pod-action-evidence path only.
