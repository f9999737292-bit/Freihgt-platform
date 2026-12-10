# Agent B integration guide (from A1)

1. Import `github.com/freight-platform/shared-go/writeauthority`.
2. Build a **verify-only** `KeyRegistry` with public keys for:
   - `iss=bintrans/api-gateway`
   - `iss=bintrans/shipment-service`
3. `NewVerifier(registry, clock)`; never load private keys into document-service.
4. Replace `DenyUnprovenDocumentWrite` allow-path only for allowlisted operations after verify.
5. Read grant from `X-Bintrans-Write-Grant` (A1 gateway header). Do not trust `X-Tenant-ID` / `X-User-ID` / `X-Company-ID` from the client.
6. Recompute request binding hash from the actual request; compare to `request_binding_hash`.
7. For file bytes, verify actual checksum with `VerifyContentChecksum`.
8. Persist `jti` spend in the **same Postgres TX** as the business mutation (`documents.write_grant_spent`) — migration GO separate.
9. Keep signing-recovery and legacy pod-uploads denied.
10. GRANT-012 / GRANT-018 / GRANT-019 / GRANT-020 remain deferred until B1/C1/A2.
