# CP-02B R1 SHA256 Manifest

Algorithm: SHA-256
Encoding: file bytes as committed (UTF-8 text).

| Path | SHA256 |
|------|--------|
| `docs/architecture/BINTRANS_CP02B_UNIFIED_AUTHORITY_CONTRACT_R1.md` | `cdda1dbb7718f85d9e0ded8720fd3b4d22150dd7a07cb00fe7727113ec32158b` |
| `docs/architecture/cp02b-r1/README.md` | `e5c33ff811005816cac63b17757700ca2889c9da499ba55f4baa1a1cf32f5b02` |
| `docs/architecture/cp02b-r1/CHANGELOG_A01_TO_R1.md` | `7b0a30cb1492965cac01792d62c644066c335ecf2cfbe97251932cb959ced343` |
| `docs/architecture/cp02b-r1/CONTROLLER_DECISIONS_A2_A7.md` | `d4a8c1148850121f2fe93a515e70475c42b4d18665f0aaf1ee99bcc532c590f0` |
| `docs/architecture/cp02b-r1/MIGRATION_DESIGN.md` | `d3db5245e0a9d4d28710cce6b6c3ca2c3fdf9b1e0b8e5716d369876cb577996a` |
| `docs/architecture/cp02b-r1/SECURITY_TEST_MATRIX.md` | `59c2a65b2a0fdd44c468348b11d87ebe382671d7f8a34bcca8b69e0b2517903b` |
| `docs/architecture/cp02b-r1/IMPLEMENTATION_OWNERSHIP.md` | `062329bff37a3f596c0c58f2113d02793bfbec666472927d85aa256311069cab` |
| `docs/architecture/cp02b-r1/CONTRACT_LIMITATIONS.md` | `54702cd3c8786045fd92c4622370d7ccfbddddc42ff0344b291786ab90bb8fff` |
| `docs/architecture/cp02b-r1/sources/AGENT_A_ORIGINAL_TRUSTED_WRITE_GRANT_CONTRACT_0.1.md` | `78f3a77e90bea75f0e1529b8dbf4b3358cdda052906595aa04d891ef80161442` |
| `docs/architecture/cp02b-r1/sources/AGENT_B_DOCUMENT_GRANT_VERIFICATION_DISCOVERY.md` | `a0db45808b16ccadd0d93ed5db92109d1ccc383feab3b43caceb509c0bff2c74` |
| `docs/architecture/cp02b-r1/sources/AGENT_C_SHIPMENT_RESOURCE_AUTHORITY_DISCOVERY.md` | `edc4fe28078513b91e75e58ac7013c2a21afaeca79daad0dc7f041c877932e4d` |

This manifest file hashes the artifacts above. Re-verify after clone:

```bash
sha256sum -c <(python - <<'PY'
print('use scripts or sha256sum on each path from the table')
PY
)
```

