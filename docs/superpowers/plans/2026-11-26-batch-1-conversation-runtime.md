# Batch 1: Persistent Conversation Runtime Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver a runnable Hertz + MySQL agent service with tenant isolation, configurable DeepSeek-compatible streaming models, asynchronous durable runs, cancellation and reconnectable events.

**Architecture:** HTTP handlers resolve a Principal and submit durable commands. A service-owned runtime claims one run per conversation, persists each model attempt and final message, and exposes transient deltas separately from durable events. MySQL owns input deduplication, queue order, conversation leases, messages and facts; no running task depends on an HTTP connection.

**Tech Stack:** Go 1.26 / toolchain 1.26.11, Hertz v0.10.6, go-sql-driver/mysql v1.10.2, MySQL 8.4. Standard net/http model transport with SSE decoding.

**Spec:** `docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md` (including the final Principal simplification).

## Global Constraints

- Go、MySQL；HTTP 框架确定使用 CloudWeGo Hertz。
- 首版先实现应用主体，UserID 留空；用户认证通过 IdentityResolver / Authorizer 扩展。
- Key 编号只在认证模块内部，不进入 Principal 或 Agent Loop。
- 同一 Conversation 的 Run 串行；不同会话并发，默认全局上限 20。
- 模型 Key 只通过服务端 Secret 引用解析，不进入会话、事件、日志或执行环境。
- 输入持久化后确认；排队输入在 Run 取得执行权前不加入模型历史。
- SSE 断开不取消 Run；持久游标含 conversation_id，瞬态 delta 不分配持久 seq。
- 业务工具、CLI 和执行环境在第二批接入；本批遇到工具调用明确失败，禁止执行半截参数或伪造成功。
- 第一批配置从文件加载，管理 CRUD 随后逐批实现；不提供未实现接口的成功占位。

## Review Focus

- Two tenants reuse one external context key: conversation, run, event and history access stay isolated (Tasks 1, 2, 5).
- Duplicate input races and same-key different payload: one durable run or a 409, never two executions (Tasks 2, 5).
- Process loss during a request: resume from committed history with a new attempt; stale owners cannot commit (Tasks 2, 4).
- Truncated SSE / incomplete tool JSON / oversized frame: never commit a partial model response or execute it (Task 3).
- Cancel, completion, shutdown and slow SSE observers race: no terminal-state overwrite, no request-owned run, no unbounded buffers (Tasks 4, 5).

## Deliverable map

`internal/core` owns domain types, errors and store/provider contracts. `internal/config` loads and validates file/environment configuration. `internal/auth` maps application keys to a stable Principal. `internal/store/mysql` implements migrations and transactions. `internal/model` implements the model protocol. `internal/agent` advances durable runs. `internal/httpapi` adapts Hertz. `cmd/cclow` owns startup/shutdown. Tests use an isolated real MySQL schema and controlled HTTP model servers; live vendor keys are not required.

### Task 1: Domain, configuration and application identity

**Files:** Create `internal/core/types.go`, `internal/core/errors.go`, `internal/core/contracts.go`, `internal/config/config.go`, `internal/config/config_test.go`, `internal/auth/auth.go`, `internal/auth/auth_test.go`.

**Interfaces:**
- Produces `core.Principal{TenantID, SubjectType, SubjectID, UserID, AllowedAgentIDs, AllowedBindingIDs}`; no credential ID.
- Produces `config.Load(path string) (*Config, error)`, `(*Config).Resolve(tenantID, bindingID, agentID string) (core.AgentConfig, error)`.
- Produces `auth.New(entries []config.AccessKey) (*Resolver,error)` and `(*Resolver).Resolve(context.Context,string) (core.Principal,error)`.
- Core types include Conversation, Run, Message, Event, Lease, ModelRequest/Response, Usage, Input and AgentConfig. Public JSON never contains API keys; model key environment variable names are references.

- [ ] Write config/auth tests that reject duplicated keys, unknown tenant/binding/model references, empty model IDs, excessive limits and fake caller identity; assert two keys resolve distinct tenants and rotation preserves SubjectID.
- [ ] Run `go test ./internal/config ./internal/auth` and observe missing implementation failures.
- [ ] Implement strict JSON loading, bounded defaults, env secret references, safe error values and constant-time key matching.
- [ ] Run `go test ./...`; expected all existing tests pass.
- [ ] Commit `feat: add tenant-aware domain configuration and identity`.

### Task 2: MySQL durable inputs, queue, events and leases

**Files:** Create `internal/store/mysql/schema.sql`, `store.go`, `commands.go`, `runtime.go`, `queries.go`, `store_test.go`, `internal/testutil/mysql.go`.

**Interfaces:**
- Produces `mysql.Open(ctx context.Context, dsn string) (*Store,error)`, `(*Store).Migrate(ctx context.Context) error`, `Close() error`.
- Implements core.Store: CreateConversation, GetConversation, ListConversations, SubmitRun, GetRun, ListRuns, RequestCancel, Claim, Renew, Admit, StartAttempt, CommitResponse, Finish, Messages, Events and Snapshot.
- Every method accepts a trusted tenant or Principal; mutating runtime methods require a Lease including owner and epoch. Commands and idempotency records commit atomically.
- Claim uses short InnoDB locking transactions; stable run input and configuration snapshots survive restart. Model requests are never made in a transaction.

- [ ] Write real-MySQL tests for concurrent deduplication, conflicting payloads, queued-message invisibility, cross-tenant access, FIFO claims, stale lease rejection and recovery after reopening the store.
- [ ] Run `go test ./internal/store/mysql`; expected missing implementation failure, then actual SQL behavior failures as implementation progresses.
- [ ] Implement embedded migrations, tenant-prefixed queries, transactional event sequencing and conditional lease writes; preserve immutable terminal states.
- [ ] Run `go test ./...` with `CCLOW_TEST_MYSQL_DSN` pointing to the task-owned instance; expected pass.
- [ ] Commit `feat: persist conversations runs and execution leases in MySQL`.

### Task 3: Configurable streaming model adapter

**Files:** Create `internal/model/openai.go`, `internal/model/openai_test.go`.

**Interfaces:** Consumes `core.ModelRequest`; produces `(*Client).Generate(ctx context.Context, request core.ModelRequest, emit func(core.Delta)) (core.ModelResponse,error)` through core.ModelProvider. ModelResponse contains text, reasoning, complete tool calls, finish reason and usage.

- [ ] Write HTTP-server fixtures for streamed text, usage-only chunks, reasoning fields, tool argument fragments, auth failure, rate limits, cancellation, malformed frames and a connection ending before a finish frame / DONE.
- [ ] Run `go test ./internal/model`; expected failure because the adapter does not exist.
- [ ] Implement bounded SSE decoding, per-request secrets, endpoint joining, context cancellation and typed error classification; complete response only after protocol termination.
- [ ] Run `go test ./...`; expected pass without external model calls.
- [ ] Commit `feat: add configurable DeepSeek-compatible streaming provider`.

### Task 4: Persistent run runtime

**Files:** Create `internal/agent/runtime.go`, `internal/agent/runtime_test.go`, `internal/agent/events.go`.

**Interfaces:** Consumes core.Store and core.ModelProvider. Produces `agent.New(store core.Store, provider core.ModelProvider, options Options) *Runtime`, `Start(ctx context.Context)`, `Close(ctx context.Context) error`, `Subscribe(tenantID,conversationID string) (<-chan core.Delta,func())`.

- [ ] Write real-store tests for one active run per conversation, independent concurrent conversations, global limit, queued input admission, cancellation, retry budget, recovered attempts, shutdown and stale owner completion.
- [ ] Run `go test ./internal/agent`; expected missing runtime failures.
- [ ] Implement polling and bounded worker capacity, persistent attempts, lease renewal, cancellation, bounded transient subscriptions and deterministic terminal commits. Retry only interrupted model work with finite attempts.
- [ ] Run `go test -race ./...`; expected pass.
- [ ] Commit `feat: execute durable asynchronous agent runs`.

### Task 5: Hertz runtime API and reconnectable SSE

**Files:** Create `internal/httpapi/server.go`, `handlers.go`, `events.go`, `validation.go`, `server_test.go`.

**Interfaces:** Produces `httpapi.New(store core.Store,runtime *agent.Runtime,resolver *auth.Resolver,cfg *config.Config) *server.Hertz` with spec paths for conversations, runs, messages, snapshot, event JSON/SSE, cancellations, catalog, info, health and readiness.

- [ ] Write boundary tests for 401/404 isolation, strict fields, missing Idempotency-Key, conflicting duplicate input, correct 202/Location, Problem Details, cross-conversation event IDs and completed-run cancellation.
- [ ] Run `go test ./internal/httpapi`; expected missing implementation failures.
- [ ] Implement Hertz-only adapters, limits, ETags where needed, safe resource DTOs and event streams. A handler owns its SSE writer; background tasks only own event channels.
- [ ] Run `go test -race ./...`; expected pass; test disconnect while a provider continues and reconnect to the committed result.
- [ ] Commit `feat: expose tenant-scoped conversation and streaming APIs`.

### Task 6: Runnable host, published contract and acceptance

**Files:** Create `cmd/cclow/main.go`, `config.example.json`, `compose.yaml`, `Makefile`, `docs/api/openapi.json`, `scripts/smoke.sh`; update `README.md` and `docs/implementation-status.md`.

**Interfaces:** `go run ./cmd/cclow -config config.local.json`; persistent MySQL migrations at startup, bounded shutdown, /v1/info only advertises implemented features, OpenAPI covers shipped routes.

- [ ] Add a host acceptance test that starts a controlled model HTTP server and real MySQL, submits through actual Hertz HTTP, reuses a request key, observes final history, cancels another run and verifies tenant isolation.
- [ ] Run it and observe missing host/startup behavior.
- [ ] Implement startup, config example, environment-only secrets, schema startup checks and shutdown; provide copy-and-run commands without real business mutations.
- [ ] Run `go test -race ./...`, `go vet ./...`, `go build ./cmd/cclow` and the HTTP acceptance test. Expected all pass with real MySQL; live DeepSeek integration remains explicitly unverified unless separately authorized credentials are supplied.
- [ ] Commit `feat: ship runnable persistent conversation service` and perform the required independent whole-branch review.

## Remaining delivery batches

2. Docker execution, CLI, generated scripts, workspace and artifacts, with invocation recovery from the start.
3. Skill discovery/loading, context budgets, output bounds and transactional compaction.
4. MCP stdio/HTTP and external knowledge retrieval adapters.
5. Feishu/Webhook ingress, context mapping and durable delivery.
6. MySQL-backed Cron, configuration APIs, fault injection and three-tenant/twenty-run acceptance.

Each later batch receives its own task plan at its implementation boundary; current design scope remains unchanged. User authorized continuous implementation, so routine implementation choices do not require another confirmation.
