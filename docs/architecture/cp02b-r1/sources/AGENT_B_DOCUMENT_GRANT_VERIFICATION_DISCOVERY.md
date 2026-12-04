# Agent B — COMMERCIAL-MVP-CP02B-DOCUMENT-GRANT-VERIFICATION-DISCOVERY

Source transcript: `3f69bc1b-5b8d-46e9-91ad-1838b90ee65e`
Baseline: `7755812522a788e54a123ed01991e8e39f0c1d53`

# COMMERCIAL-MVP-CP02B-DOCUMENT-GRANT-VERIFICATION-DISCOVERY

AGENT=B
STAGE=COMMERCIAL-MVP-CP02B-DOCUMENT-GRANT-VERIFICATION-DISCOVERY
CURRENT_MAIN=7755812522a788e54a123ed01991e8e39f0c1d53
PR408_MERGED=YES
PR408_HEAD_IS_ANCESTOR=YES
GRANT_FORMAT_ON_MAIN=ABSENT
PRODUCT_CODE_CHANGED=NO
MIGRATION_REQUIRED=NO
IMPLEMENTATION_SCOPE_READY=YES
FINAL_VERDICT=READY_FOR_AGENT_A_CONTRACT

## Integration points

DOCUMENT_VERIFIER_INTEGRATION_POINTS=services/document-service/internal/http/router.go NewRouter; services/document-service/internal/http/handlers/document_write_authority.go; handlers that currently call trustedTenantID; services/document-service/cmd/server/main.go

Сейчас `NewRouter` вешает `DenyUnprovenDocumentWrite` на 14 write-маршрутов и не вызывает следующий handler. Signing recovery остаётся на `RejectSigningRecovery`. Shipper и carrier routes остаются GET.

Будущий verifier заменяет deny только на маршрутах, для которых Agent A определил operation. Он проверяет grant до handler, до PostgreSQL и до object storage. Проверенные tenant, company, subject, operation и resource передаются в context. `trustedTenantID` сейчас читает `X-Tenant-ID`; для разрешённых write он должен читать только context verifier. Несовпадение body, URL и grant даёт отказ до записи. Отсутствие ключа verifier, просрочка, чужой audience и недоступная зависимость дают отказ.

Маршруты вне первого scope сохраняют текущий deny. `POST /v1/documents/{id}/signing-recovery` не подключается к verifier.

## Authorized operations

AUTHORIZED_WRITE_OPERATIONS=document.create; document.file.upload; document.attachment.create; document.attachment.finalize; document.ready_for_signing; document.cancel; document.archive

Это соответствует существующим handlers:

- `POST /v1/documents` — `DocumentHandler.Create`
- `POST /v1/documents/{id}/files` — `AddFile`
- `POST /v1/documents/{id}/attachments` — `AttachmentHandler.Create`
- `POST /v1/documents/{id}/attachments/{attachmentId}/finalize` — `Finalize`
- `POST /v1/documents/{id}/ready-for-signing` — `ReadyForSigning`
- `POST /v1/documents/{id}/cancel` — `Cancel`
- `POST /v1/documents/{id}/archive` — `Archive`

Вне этого scope остаются versions, attachment signatures, signing sessions, session signatures и оба POD-контура. Signing recovery, реальная подпись и провайдер ЭДО остаются закрытыми.

## Resource binding

CREATE_RESOURCE_BINDING=tenant+company+subject+operation document.create; document ID создаёт сервер; optional related entity должен совпасть с grant

У create ещё нет document ID. Grant не может доказать authority через клиентский document ID. Он связывает tenant, company, subject и operation. `DocumentRepository.CreateDocument` уже создаёт document и первую version в одной PostgreSQL-транзакции и возвращает серверный ID. Body `tenant_id` и `owner_company_id` должны совпасть с grant. Если body содержит `related_entity`, его type и ID должны совпасть с resource grant. Grant для другого document ID create не разрешает.

RESOURCE_AUTHORITY_CHECK=URL document ID, tenant и company сравниваются с grant и сохранённой строкой до мутации

Для file, attachment, finalize и state URL `{id}` равен document resource grant. Tenant и company grant сравниваются со строкой документа внутри существующей транзакции мутации. Чужой tenant и чужая company дают отказ без отдельного признака существования. Подмена ID в URL или body не переопределяет grant.

## Transaction and replay

TRANSACTION_BOUNDARY=проверка grant до side effect; запись документа остаётся в текущей DB-транзакции; object storage остаётся вне неё

Verifier выполняется до `Create`, `Put` и intent insert. Отказ verifier не открывает транзакцию и не пишет объект. Существующая DB-транзакция document+version сохраняется. Attachment по-прежнему пишет объект до DB и удаляет его при ошибке DB. Подтверждение grant нельзя фиксировать отдельно от бизнес-записи: при будущем хранении одноразового идентификатора он должен commit-иться в той же PostgreSQL-транзакции, что и document или upload intent.

REPLAY_PROTECTION_DESIGN=короткий exp и jti в контракте Agent A; POD использует существующий idempotency key; новая таблица grant в этот scope не входит

Повторный grant с тем же jti после успешной записи должен возвращать прежний результат, а не создавать второй document. Для POD intent это уже делает `FindIntentByIdempotency`: повтор с тем же tenant и key возвращает сохранённый intent. Content и complete должны повторять сохранённый результат при том же upload и checksum. Для document create отдельного idempotency key нет. Устойчивое одноразовое потребление jti потребовало бы новой таблицы, поэтому в первый scope оно не входит. До появления такого контракта Agent A задаёт короткий `exp`, а document-service отклоняет просроченный или повторно предъявленный grant по правилам этого контракта. Несовпадение resource в повторном запросе — отказ, даже если idempotency key совпал.

## POD

POD_WRITE_DESIGN=legacy /internal/v1/pod-uploads остаётся закрытым; pod-action-evidence получает caller и shipment proof из grant

`PODUploadService.CreateUploadIntent` уже проверяет `transport.shipments` по tenant, shipment и driver, но маршрут закрыт middleware. Этот legacy route не открывается, пока отдельное подтверждение полномочий не назовёт его operation. Исполнительский POD остаётся на `/internal/v1/pod-action-evidence`.

J_408_POD_LOW_001_FIX_PLAN=`X-Internal-Service-Name` перестаёт быть личностью caller. Caller берётся из claim grant, выпущенного Agent A, и сравнивается с `shipment-service`. Неподписанный header игнорируется. Dedicated token остаётся транспортным допуском, но сам по себе shipment не доказывает.

J_408_POD_MED_001_FIX_PLAN=`CompanyExists` не считается правом на перевозку. Body shipment, execution, tenant и company сравниваются с grant. Доказательство, что перевозка принадлежит tenant и caller, поставляет контракт Agent C внутри grant либо отдельным ответом shipment-service. Несовпадение или недоступность проверки даёт отказ до `InsertIntent`.

## HTTP E2E

HTTP_E2E_PLAN=после verifier заменить seedCompletedPODFixture на intent, content и complete через HTTP; fixture не является business pass

`tests/bintrans-e2e-transport-flow/transport_flow_test.go` сейчас доказывает HTTP-отказ и затем вставляет completed POD через SQL. Будущий тест получает grant тестовым issuer того же контракта, выполняет intent, content и complete, затем проверяет одну POD-строку и один file. Financial closing читает эту HTTP-строку. Пока verifier не реализован, fixture остаётся и не считается успешной загрузкой.

## Files and tests

REQUIRED_FILES=
- packages/shared-go grant contract package, владельцем формата является Agent A; document-service его импортирует и не создаёт второй формат
- services/document-service/internal/http/handlers/document_write_authority.go
- services/document-service/internal/http/router.go
- services/document-service/internal/http/handlers/document_handler.go
- services/document-service/internal/http/handlers/attachment_handler.go
- services/document-service/internal/http/handlers/pod_action_evidence_handler.go
- services/document-service/internal/service/pod_action_evidence_service.go
- services/document-service/cmd/server/main.go
- services/document-service/internal/http/document_write_authority_router_test.go
- services/document-service/internal/http/document_write_matrix_test.go
- services/document-service/internal/http/pod_action_router_test.go
- tests/bintrans-e2e-transport-flow/transport_flow_test.go

REQUIRED_TESTS=positive create, file upload, attachment create, attachment finalize, ready-for-signing, cancel, archive; missing grant; invalid grant; expired grant; wrong operation; foreign tenant; foreign company; URL resource substitution; body resource substitution; replay of the same grant; dependency unavailable; signing recovery remains 403; shipper and carrier reads remain open; legacy pod-uploads remains denied; pod-action caller spoof denied; pod-action shipment mismatch denied; HTTP E2E intent, content, complete and replay without SQL fixture

## Contract dependencies

AGENT_A_CONTRACT_DEPENDENCIES=единый формат grant: issuer, key id, audience document-service, algorithm, exp, jti, tenant, company, subject, operation, resource type и resource ID. Gateway выпускает grant после JWT. Document-service только проверяет подпись и claims. Свой формат не создаётся.

AGENT_C_CONTRACT_DEPENDENCIES=membership компании и доказательство shipment, driver, execution и action. Document-service сравнивает эти claims с URL и body. Источник проверки принадлежит shipment-service, identity-service и company-service. При недоступности источника запись закрыта.

MIGRATION_REQUIRED=NO
IMPLEMENTATION_SCOPE_READY=YES
PRODUCT_CODE_CHANGED=NO
FINAL_VERDICT=READY_FOR_AGENT_A_CONTRACT
