# Runtime / Admin Architecture Refactor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver the approved B/C separation, public/project models, real project debugging and independently deployed management Web, with durable execution preserved.

**Architecture:** Runtime and management own their HTTP handlers, authentication, views and OpenAPI. Application services enforce resource ownership before shared transactional storage and the Agent execution engine; management can observe and operate production tasks but submits inputs only to debug contexts. One Go core and MySQL remain; a separate Go Web host provides the management browser session and fixed-target proxy.

**Tech Stack:** Go 1.26, Hertz, MySQL, React/TypeScript/Vite; existing dependencies and standard library.

**Spec:** `docs/superpowers/specs/2026-11-26-runtime-admin-boundary-design.md` (approved, including B/C isolation revision).

## Global Constraints

- C `/v1/*`, B `/admin/v1/*`, verified ingress `/ingress/v1/*`; no cross-credential acceptance or cross-domain HTTP calls.
- One administrator manages all projects. Retire T, alias old platform deployment reference, remove credential Binding grants; retain Agent restrictions.
- User/service/channel/debug ownership must cover lists, details, SSE, files, downloads, caches and cursors; opaque keys remain usable, trusted identity adapter remains extensible.
- Retain durable Run/Operation/Delivery state machines, FIFO, pinned configuration, unknown-result handling and HTTP/SSE replay semantics.
- Platform resources have explicit scope and independent storage; no fake tenant. Existing project model references migrate explicitly.
- B debug writes cannot target production contexts or use production attachments. CLI side effects follow the selected real environment.
- Core serves no SPA. Web credentials stay server side; opaque Cookie sessions, Origin/CSRF checks, streaming proxy and no arbitrary upstream.
- No new services beyond core/Web, RBAC, user accounts, Redis or message queue.
- User explicitly permits substantial refactoring/rewriting and requests implementation now; execute inline without another plan approval round.

## Review Focus

- Restricted legacy keys (including an explicit empty Binding list) must fail migration rather than gain scope: Tasks 1/2.
- Same key and external conversation string used by different users must not share responses, files or contexts: Task 2.
- Admin paths containing project A and object B must fail even for the universal administrator: Tasks 3/5.
- Debug command with production IDs or a forged metadata purpose must not mutate production contexts: Task 5.
- Logout/expiry during SSE or Range transfer must not leak credentials, buffer streams or cancel the underlying Run: Tasks 7/9.

## File Structure

- `internal/core/access.go`: trusted resource access modes, stable ownership and subject identity helpers.
- `internal/auth/`: independent application/admin resolution, legacy key checks and trusted adapter contract.
- `internal/application/`: runtime and management use cases, shared access enforcement; no Hertz imports.
- `internal/httpapi/`: composition/transport primitives and independently typed runtime/admin/ingress handlers; no path-derived auth.
- `internal/store/mysql/`: additive ownership/schema migration, scoped SQL, platform resource repository; existing durable execution machinery remains here.
- `internal/control/`, `internal/config/`, `internal/secret/`: scoped model references, validation, versioned secrets and immutable resolution.
- `internal/webconsole/`, `cmd/cclow-web/`: administrator session, proxy and static asset host.
- `web/src/`: management-only UI, project selection, public/project model choice, runtime monitoring and real debugging.
- `docs/api/`, `scripts/`, `README.md`: separately generated contracts, migration tooling, deployment and acceptance documentation.

### Task 1: Explicit identities and safe credential migration

**Files:** Create `internal/core/access.go`, `internal/auth/boundary_test.go`; modify `internal/auth/auth.go`, `internal/core/control.go`, `internal/config/config.go`, `internal/store/mysql/credentials.go`, `cmd/cclow/main.go` and corresponding tests.

**Interfaces:** Produce `core.PurposeAdmin`, trusted `core.ResourceAccess`, `core.Principal.SubjectKey() string`, `auth.Resolver.SetAdminKey(string) error`, `config.Config.AdminKeyReference() (string,error)`. Existing `ResolveCredential(ctx,key)` returns only admin/runtime for accepted external credentials.

- [ ] Write `TestAdminAndApplicationAreDifferentIdentities`, `TestLegacyRestrictedCredentialRequiresMigration`, `TestAdminOnlyBootstrap` and alias-conflict tests. Assert admin identity has no tenant, [] legacy Binding is rejected, revoked/legacy T cannot authenticate, user input cannot select admin.
- [ ] Run `go test ./internal/auth ./internal/config ./cmd/cclow` and observe the new assertions fail for missing behavior.
- [ ] Implement explicit identity purpose, safe key migration and zero-application-key bootstrap; remove new Binding-grant writes and public fields, keep legacy decoding only for migration.
- [ ] Run the same command to PASS; update old tests whose intentional T/Binding behavior was superseded, retaining legacy rejection coverage.
- [ ] Commit the identity boundary.

### Task 2: Ownership, caches, files and SQL migration

**Files:** Modify `internal/store/mysql/{store,commands,queries,input_files,artifacts,conversation_patch,request_lookup,schedules,schedule_firings}.go`, `schema.sql`, `internal/core/{types,schedules}.go`; create `internal/store/mysql/access.go`, `access_test.go`, migration tests.

**Interfaces:** Consume `Principal.SubjectKey` and `ResourceAccess`; produce reusable `core.CanAccessConversation(Principal,Conversation) bool`, ownership-aware list options and migration/report APIs. Tenant-only Store reads remain internal; application services must authorize their results.

- [ ] Write real-MySQL `TestUserOwnershipAcrossListsCachesAndFiles`, `TestExternalContextOwnerNamespace`, `TestLegacyOwnershipMigrationDoesNotRerunWork`, `TestCursorCannotCrossIdentity` and schedule-scope migration tests.
- [ ] Run `go test ./internal/store/mysql -run 'Ownership|OwnerNamespace|LegacyOwnership|CursorCannot|ScheduleScope' -count=1` with an isolated test database; observe failures.
- [ ] Add additive columns/indexes and deterministic trusted migration. Derive owner server side, include user in request identity, filter SQL before pagination, enforce upload/attachment ownership, preserve nil-user cache identities and old task IDs. Ambiguous resources become management only.
- [ ] Run `go test ./internal/store/mysql` with the real database to PASS, including existing FIFO/recovery/concurrency tests.
- [ ] Commit ownership and migration.

### Task 3: Separate runtime and management applications/transports

**Files:** Create runtime/management application service files and independent admin transport/view files; reorganize `internal/httpapi/{server,handlers,control,checks,diagnostics,schedules,resolutions,deliveries,events,files,input_files,compactions,operations_policy}.go`; retire `web.go` core SPA hosting.

**Interfaces:** Runtime service consumes trusted application principal; management service consumes admin identity plus explicit URL project. Each transport registers its own handlers and maps its own DTOs; shared services never issue HTTP requests to another domain.

- [ ] Write `TestBoundaryCredentialMatrix`, `TestRetiredManagementPathsGone`, `TestAdminObjectProjectMismatch`, `TestRuntimeCatalogOnlyAPIBindings` and contract-domain independence assertions.
- [ ] Run `go test ./internal/httpapi -run 'Boundary|Retired|ProjectMismatch|CatalogOnly|Domain' -count=1`; observe old mixed routing fail.
- [ ] Replace `purposeAllows` with explicit registration/auth. Migrate management operations to project paths. Add B observation/cancel services and views, retain C 30 operations; no generic B create/submit/file-write mirrors. Return 410 for known retired management routes. Remove static hosting from core.
- [ ] Run `go test ./internal/httpapi ./internal/application/... -skip TestApprovedHTTPContractMatchesRoutesAndOpenAPI` to PASS with migrated functional tests and independent views; the obsolete 131-route oracle is replaced and run in Task 6 after model/debug routes exist; verify read/download auth occurs before ETag/304.
- [ ] Commit separate application and transport boundaries.

### Task 4: Platform/project models and pinned secrets

**Files:** Create platform repository and tests in `internal/store/mysql/`; extend `internal/control/`, `internal/config/`, `internal/secret/` and B model handlers; update Agent configuration schema.

**Interfaces:** Produce `core.ModelRef{Scope,ID}` and explicit scoped secret version references, `Manager.AvailableModels(ctx,tenant)` and platform CRUD/check services. Runtime resolves a complete pinned configuration through the existing config interface.

- [ ] Write tests for identical platform/project IDs, explicit scope requirement, cross-project secret rejection, secret rotation during a queued Run, public-model dependencies and project-scoped async checks.
- [ ] Run `go test ./internal/control ./internal/config ./internal/secret ./internal/store/mysql -run 'Platform|ModelRef|ScopedSecret|Pinned' -count=1`; observe failures.
- [ ] Implement independent platform resource/revision storage, model-only platform secrets, reference migration, validation and version-pinned resolution. Reuse project check queues; no global Operation lifecycle.
- [ ] Run the full four-package suite with MySQL to PASS.
- [ ] Commit public/project model support.

### Task 5: Debug commands, ingress identity and worker scope

**Files:** Create B debug service/handlers/tests; modify `internal/channel/{service,feishu}.go`, scheduler integration, input-file use cases, B diagnostic filters and SSE subscription auth.

**Interfaces:** Produce create debug conversation, submit debug Run, upload/delete debug file use cases; reads use B observation services. Verified ingress establishes trusted channel owner and Feishu actor, scheduler executes fixed targets without a long-lived admin token.

- [ ] Write `TestDebugCannotTargetProduction`, `TestDebugAttachmentsCannotCrossDomains`, `TestDebugRunUsesRealEngineWithoutDelivery`, `TestVerifiedGroupContextAndActor` and expired SSE identity tests.
- [ ] Run focused HTTP/channel/scheduler tests and observe failures.
- [ ] Implement server-owned `_debug`, debug commands/attachments, reserved source fields, admin-only views, reliable ingress user mapping and fixed schedule targets. Heartbeats recheck expiry/revocation; disconnect does not cancel Run.
- [ ] Run `go test ./internal/httpapi ./internal/channel ./internal/scheduler ./internal/agent` with MySQL to PASS.
- [ ] Commit debug and internal execution identities.

### Task 6: Independent standard contracts and existing protocol corrections

**Files:** Split `docs/api/` runtime/admin contract generation; update contract tests, JSON Schemas and HTTP conditional/pagination handlers; update API integration docs and scripts.

**Interfaces:** Runtime contract contains 30 runtime + ingress/public infra operations; management contract contains its 131 + protected metrics. IDs and schemas do not refer to the opposite HTTP contract; shared wire primitives remain identical.

- [ ] Write route/spec exact-coverage, separate required-create/rotation, Key pagination/revocation replay, conditional reads, Range/CORS and MCP null/[] semantic tests.
- [ ] Run focused contract/HTTP tests and observe assertions fail.
- [ ] Generate contracts from domain-owned declarations; align documented semantics and implemented routes, `/triggers`, key mutation conditions and management operation targets.
- [ ] Run contract checks and HTTP suite to PASS; machine-check all 131 legacy primary mappings and 167 target operations.
- [ ] Commit standard contracts and compatibility documentation.

### Task 7: Independent Web service with administrator sessions

**Files:** Create `internal/webconsole/{server,session,proxy}.go`, tests and `cmd/cclow-web/main.go`; update deployment examples and Vite proxy.

**Interfaces:** `webconsole.New(Options) (http.Handler,error)` accepts fixed core URL, admin key environment reference, origin, asset root and explicit local HTTP option. `/console/session` POST/GET/DELETE; fixed B-only proxy preserves SSE and file protocol.

- [ ] Write real HTTP tests for login/cookie flags, eight-hour absolute/30-minute idle expiry, CSRF/Origin rejection, proxy path/upstream restriction, key/identity header stripping, SSE flush and Range forwarding.
- [ ] Run `go test ./internal/webconsole ./cmd/cclow-web`; observe missing behavior.
- [ ] Implement standard-library server-side sessions and streaming reverse proxy. Keep management key out of assets/storage/responses/logs; close sessions/subscriptions on logout, keep Core Run running.
- [ ] Run both package suites to PASS and build both Go binaries.
- [ ] Commit independent Web host.

### Task 8: Management-only frontend and real workbench

**Files:** Rework `web/src/{App,api,connection,Settings,Platform,resources,ResourceForm,SchemaFields,styles,main}` and create focused login/project/workbench/monitoring components and tests. Reuse established visual assets and approved prototype flows.

**Interfaces:** Browser uses same-origin session/B endpoints only; runtime client example stays outside management bundle. Session state has no model/admin/application keys; project selection resolves through B list API.

- [ ] Write browser tests for one login/all projects, project creation→model→Agent→Feishu route, explicit local/Docker environment choice, public/project model selection and real debug SSE/cancel/recovery.
- [ ] Run `npm test` and observe old key-switching/mixed API flows fail new expectations.
- [ ] Replace credential connection tabs with project-centered navigation, public model management, configuration forms and real debugging/monitoring. Match actual backend schemas and resource versions; show actionable errors in Chinese.
- [ ] Run `npm test` and `npm run build` to PASS; inspect desktop/mobile UI and real network requests.
- [ ] Commit management frontend.

### Task 9: Acceptance, migration tools, review and delivery

**Files:** Update `scripts/acceptance.sh`, migration/deployment documentation, README and implementation status; add cross-layer acceptance cases where unit tests do not cover the path.

**Interfaces:** Deployable `cclow` + `cclow-web`; migration inventory reports IDs/classification only. No automatic production database switch or unknown command replay.

- [ ] Test populated legacy migration twice, restricted-key refusal and old Run/Delivery identity preservation using isolated MySQL schemas.
- [ ] Run real API acceptance through Web session and Core: manage two projects, shared/public + own models, call C as two users, run B debug, SSE reconnect, admin cancellation, file download and scheduled trigger.
- [ ] Run `go test ./...` with real MySQL, `go vet ./...`, `npm test`, `npm run build`; inspect actual UI and package builds.
- [ ] Dispatch the single fresh whole-change reviewer required by executing-plans; fix significant findings with regression tests and rerun affected/full suites.
- [ ] Update status/docs, commit and push the existing feature branch. Preserve user's active local data and processes until the new deployment is reviewable; perform any authorized local switch with backup/inventory and report URLs/commands.

## Self-review

The tasks cover spec sections 1–17 and appendix: identities/migration (1–3), resource visibility/caches (2), two contracts and admin behavior (3/6), public models (4), debugging/worker/ingress/SSE (5), Web (7/8), protocol corrections (6), acceptance and rollout (9). All shared interfaces have one owner; spec takes precedence over task implementation details. Native inline execution is selected under the user's explicit instruction to start and refactor substantially.
