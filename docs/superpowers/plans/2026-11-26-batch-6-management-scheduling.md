# Batch 6: Management, Scheduling and Operational Completion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Complete the approved lightweight core with persistent management, scheduled runs, input files, explicit uncertain-execution recovery and a verified public API.

**Architecture:** Keep one Go process and MySQL. A small control module stores immutable typed resource revisions and encrypted write-only secrets; it composes validated configuration snapshots for new Runs while old Runs retain their configuration. Durable schedules submit through the same transactional queue. Input files and operator resolutions extend the existing file and execution boundaries. No new service, queue product, login UI or permission product.

**Tech Stack:** Existing Go/Hertz/MySQL/Docker, standard AES-GCM and crypto/rand, robfig/cron/v3 v3.0.1 (official package source verified before use).

**Spec:** docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md §§8–10, 12–14, 18.1–18.20.

## Global Constraints

- P platform administration, T tenant_config and A app_runtime are credential purposes, not user roles. Stable Principal has tenant/subject information and no credential ID. User identity remains an interface.
- The deployment bootstrap P key and AES-GCM master key are environment references, never tenant-managed values. Existing file keys default to tenant_config for backward compatibility; explicit runtime keys are restricted.
- Persisted configuration survives restart; immutable Run snapshots preserve definitions. Secret values resolve at the actual call, and revoked credentials/secrets reject subsequent starts. No raw secret in API responses, revision documents or logs.
- Every API path in the approved §18 inventory must have real behavior and an OpenAPI operation. Do not register success-shaped placeholders. Configuration checks are explicit minimal/read-only operations, never a business invocation.
- Config PATCH/DELETE requires If-Match (428 missing, 412 stale); merge patch clears optional fields and replaces arrays. Idempotent replay is checked before stale preconditions.
- Tenant APIs cannot reference arbitrary host environment names or file paths. API secrets must belong to the same tenant and correct purpose; files/skills/CLI mounts remain in managed tenant roots.
- Cron is standard five fields, IANA timezone default Asia/Shanghai. Persist next occurrence and unique firing; coalesce/skip misfires and skip overlaps. Manual trigger does not consume regular occurrence.
- Input uploads <=20 MiB, immutable scoped IDs; Run submission atomically references ready files, deletion of referenced files returns 409. Model/file tools see logical references and isolated staged paths.
- needs_attention never blindly resumes. T supplies explicit confirm_result, terminate or authorize_retry with reason and invocation identity; retain audit and paired tool history.
- No live vendor/company mutation or real Feishu message during verification. Keep master unchanged and publish only reviewable feature work under existing user authorization.

## Review Focus

- Cross-tenant secret/resource references, key purpose escalation, revoked credentials and stale configuration must fail closed, including concurrent API updates and a second process (Tasks 1–2).
- Upload/delete/Run races, symlink escapes and retained artifacts must not expose host paths or another tenant's bytes (Task 3).
- Recovery, manual resolution and generated process tools must not repeat ambiguous business side effects or break assistant/tool pairs (Tasks 4,6).
- Duplicate schedulers, process loss at firing, DST/timezone and long downtime must not create duplicate scheduled Runs or unbounded catch-up (Task 5).
- Claimed capabilities, checks, OpenAPI and docs must match real behavior; three-tenant/twenty-task failure and restart tests must use the same production persistence paths (Tasks 7–8).

## Task 1: Durable control records, purpose credentials and secret vault

**Files:** core/control.go; store/mysql/control.go, schema.sql, control_test.go; auth/auth.go; internal/secret/vault.go, vault_test.go; config/config.go; host wiring.
**Interfaces:** ControlRepository has Get/List/MutateResource with resource kind/id, immutable revision, ETag CAS, request-key replay and secret-free public body; private encrypted value stored separately. AccessKey metadata records purpose, stable subject/scopes, SHA256 credential digest, expiry/revocation; Create/Rotate returns plaintext once with idempotent response encrypted at rest. Tenant enabled flag checked during credential resolution. core.SecretResolver.Resolve(ctx,tenant,purpose,reference) returns value/version or safe error; env references remain deployment-only, managed refs use secret:<id>. Vault AES-GCM binds tenant/id/version/purpose as AAD.
- [ ] RED: MySQL reopen/CAS conflict and idempotent replay; tenant isolation and credential rotation/revocation/stable SubjectID; ciphertext does not contain plaintext, wrong tenant/purpose/revocation rejected. Run focused tests and observe failure.
- [ ] Implement records/revisions, encrypted vault, persistent purpose auth plus optional deployment P bootstrap. Avoid credential IDs in Principal; attach purpose to auth context separately.
- [ ] GREEN: focused tests and full real MySQL/Docker race suite. Commit `feat: persist management credentials and encrypted secrets`.

## Task 2: Validated live configuration and complete CRUD APIs

**Files:** internal/control/configuration.go/resources.go; config parsing/snapshot hooks; httpapi/control.go; auth middleware purpose checks; provider/environment secret resolver injection; host; OpenAPI/tests.
**Interfaces:** Manager.Snapshot(ctx) composes file bootstrap with persisted tenant resources, validates typed references and returns immutable Config; new Run/ingress/catalog reads use this source. CRUD for tenants/keys and all §18 config collections: model-profiles,secrets,environments,cli-bindings,skills,mcp-servers,knowledge-sources,process-tools,agents,channel-bindings,webhook-endpoints; tenant defaults/revisions/validations. Resource schema validation precedes commit; retired dependencies 409. Tenant-safe API references only, env refs in file bootstrap still supported. All actual outbound adapters use SecretResolver with tenant and purpose, including MCP connection renewal. Runtime guard checks tenant/binding/secret revocation before new effects; cancellation intent handles disabled tenants.
- [ ] RED: real HTTP P/T/A allow/deny matrix; config change affects new Run not queued snapshot; restart persists updates; invalid reference and stale ETag fail; secret write/read/rotate/retire and cross-tenant/path/env escape denied; concurrent independent managers observe writes.
- [ ] Implement typed validation, atomic mutation, live snapshot, scoped secret calls, handlers and real OpenAPI schemas. Explicit file bootstrap compatibility, no user/RBAC expansion.
- [ ] GREEN: focused API/provider tests and full race suite. Commit `feat: manage versioned tenant resources through standard APIs`.

## Task 3: Input files and remaining conversation/execution views

**Files:** core/files.go; store/mysql/files.go/diagnostics.go; environment staging; artifact local support; httpapi/files.go/diagnostics.go; schema/OpenAPI/tests.
**Interfaces:** File ready/deleted metadata with Subject ownership and SHA256; multipart POST/list/get/content/delete; SubmitRun locks and attaches scoped file_ref inputs in the same transaction; isolated readonly input staging for Docker. PATCH conversation supports title/metadata/active/archived with CAS. Model-attempt/tool-invocation/log/workspace read DTOs expose bounded safe summaries, no private reasoning or host paths.
- [ ] RED: upload→Run→Docker read, cross-tenant/subject denial, delete-reference race and restart; 20MiB bound/safe name; conversation archive/ETag; diagnostics omit private secrets/reasoning/path.
- [ ] Implement file lifecycle/staging, immutable references and all diagnostics routes; artifacts remain separate outputs.
- [ ] GREEN: focused HTTP/MySQL/Docker tests and full race suite. Commit `feat: add scoped input files and execution diagnostics`.

## Task 4: Schema-declared process tools

**Files:** core process config; internal/processtool; environment Docker command support; control resource validation; router/host tests.
**Interfaces:** ProcessTool ID/name/description/input_schema/output_schema, command argv, execution environment reference and allowed secrets. Structured JSON stdin/stdout runs only inside existing isolated Docker environment, durable invocation ID/recovery semantics reused; validate both schemas, bound output, never host shell. Agent selects process_tool_ids.
- [ ] RED: model discovers declared tool, input JSON delivered inside container and validated output returns; invalid schema avoids start, ambiguous recovery never replays, env secrets scoped and file paths isolated.
- [ ] Implement adapter and exact frozen definition routing, real resource configuration and docs.
- [ ] GREEN: Docker end-to-end and full race suite. Commit `feat: execute declared process tools in isolated environments`.

## Task 5: Persistent schedules and manual triggering

**Files:** core/schedules.go; internal/scheduler; store/mysql/schedules.go; httpapi/schedules.go; schema/host/OpenAPI/tests.
**Interfaces:** Schedule has cron or interval_seconds, timezone, enabled, binding/agent, input, independent(default)/existing conversation, overlap skip, misfire coalesce(default)/skip, next_run_at/version. MySQL firing transaction locks schedule, commits unique(schedule,scheduled_for), queued Run and next point together; same SubmitRun internals via transaction helper. GET/POST/PATCH/DELETE/triggers/firings as §18.14. Worker scans bounded due rows, skips disabled tenant/binding and capacity overflow without silent success.
- [ ] RED: two workers one occurrence one Run; crash/reopen; long downtime coalesces one/skip; timezone/DST cron validation; overlapskip, manual idempotency and unchanged nextpoint; final delivery reuse.
- [ ] Implement standard five-field cron, persisted polling worker and APIs, no per-schedule goroutine/timer authority.
- [ ] GREEN: focused scheduler/HTTP tests and full race suite. Commit `feat: schedule durable tenant agent runs`.

## Task 6: Explicit uncertain execution resolutions

**Files:** core/resolutions.go; store/mysql/resolutions.go and runtime/cancel; httpapi/resolutions.go; schema/OpenAPI/tests.
**Interfaces:** POST /runs/{id}/resolutions with If-Match, action(confirm_result/terminate/authorize_retry), invocation_id, reason and optional result; GET history. Transaction verifies needs_attention and uncertain pending invocation, preserves audit and assistant/tool pairing. Confirm writes result and requeues same Run, retry creates a new invocation identity mapped to the same model tool call with explicit authorization, terminate settles remaining calls as canceled then finishes. needs_attention cancellation intent does not make an unclaimable canceling Run.
- [ ] RED: unknown Docker/MCP never autostarts; each explicit action closes/retries exactly chosen invocation; concurrent/stale actions conflict; reopen preserves audit; terminate releases follow-up FIFO, cancel remains resolvable.
- [ ] Implement fenced resolution commands and auditable operation outcomes; no generic resume endpoint.
- [ ] GREEN: MySQL/runtime/API recovery regressions and full race suite. Commit `feat: reconcile uncertain tool execution explicitly`.

## Task 7: Real asynchronous checks and operational limits

**Files:** internal/control/checks.go; async operation store/worker; HTTP routes; metrics/limits; host; OpenAPI/tests.
**Interfaces:** resource checks/Skill refresh create Operations; model minimal inference, environment minimal container, MCP handshake/discovery, knowledge readonly probe, channel config/token check without message, CLI validation no business call. MCP tools endpoint returns bounded discovered cache. Async operations cancel only supported work and use leases/recovery. /metrics low-cardinality counters; configurable CORS whitelist; tenant/global queue and active ceilings with 429/Retry-After. Tenant disable stops new effect starts and registers active cancellation.
- [ ] RED: checks never business mutate, reopen operation worker; purpose/scope and cancel behavior; unavailable dependencies safe errors; three tenants and 20 queued/active tasks enforce capacities and independent FIFO.
- [ ] Implement only actual advertised check behavior, safe metrics and standard error details; no hidden user permission layer.
- [ ] GREEN: capacity/failure/restart integration plus full race suite, vet and host build. Commit `feat: add safe resource checks and runtime operations`.

## Task 8: Contract audit, deployment guide and publication

**Files:** docs/api/openapi.json and contract tests; README/config examples; docs/implementation-status.md; docs/reviews/batch-6.md; GitHub CI/deployment example; native Feishu design implementation section.
**Interfaces:** all 131 approved method/path pairs map to real registered routes and schemas. Reproducible MySQL8/Docker acceptance suite with fake vendors and 3 tenants/20 tasks. Documentation distinguishes tested controlled dependencies from deployment live credentials. Push codex/agent-core and create reviewable draft PR targeting master under existing authorization; no master merge.
- [ ] RED: spec inventory versus route/OpenAPI audit and security/capability assertions, run and inspect omissions.
- [ ] Complete real gaps found; add quickstart, configuration/resource API examples, schedule/files/resolution/deployment boundaries and exhaustive decision records. Update native Feishu doc carefully without erasing existing content.
- [ ] GREEN: full real MySQL/Docker race suite, go vet, go build; independent whole-batch review then one verified fix pass. Archive rulings/minors, clean only this plan scratch, publish reviewable feature branch and PR, stop task-owned test daemons. Commit documentation and report precise tested/untested limits.
