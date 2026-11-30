# Batch 2: Durable Tools and Docker Environment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let an Agent generate scripts, use installed CLI commands and files, and publish artifacts in an isolated recoverable Docker execution environment.

**Architecture:** A committed assistant tool batch creates stable invocations before any external work. Each invocation maps to a deterministically named Docker container; the runtime inspects existing execution before starting or collecting it. MySQL owns tool intent/results and the conversation lease. Container tasks and a per-conversation persistent workspace survive Go process exit.

**Tech Stack:** Existing Go 1.26 / Hertz / MySQL. Docker Engine API over a Unix socket, protocol v1.47 with an explicit minimum-version check. Standard HTTP, tar and filesystem libraries. Python 3 execution image for shell/file operations.

**Spec:** `docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md`, especially §§7.1–7.2, 9.4–9.8, 10 and 14.1.

## Global Constraints

- No generated code runs on the Go host. No Docker socket/model keys/other tenant data are mounted into Agent containers.
- Stable invocation IDs and persisted intent precede execution. Recovery never blindly reruns an ambiguous command.
- Default tool batch order is serial. Do not let the model consume an incomplete batch.
- Canceled tasks must be stopped and accounted for before the next conversation run executes. Shutdown leaves discoverable containers.
- Nonroot user, read-only root filesystem, no-new-privileges, cap-drop ALL, bounded memory/CPU/PIDs/time/output and explicit network selection.
- Default retain workspace, task containers and artifacts; no destructive implicit cleanup. Immutable artifacts have logical IDs and tenant ownership.
- CLI credentials remain explicit tenant-scoped environment references, never platform/model credentials.

## Review Focus

- Crash between create and start or successful completion and SQL collection: attach by stable identity; do not restart an exited container (Tasks 1–3).
- Docker task disappears after possible start: block the conversation as needs_attention, including pending follow-ups (Tasks 1, 3).
- Tool batch partially succeeds before cancel: preserve committed results, close remaining call pairs explicitly, and block if cancellation cannot be confirmed (Task 3).
- Malicious symlinks/absolute paths/traversal and mutated published files: file tools cannot escape workspace; artifact downloads preserve original bytes (Tasks 2, 4).
- Expired execution owner returns after new owner: epoch rejects writes; stable external identity prevents duplicate command starts (Tasks 1–3).

## Task 1: Persist tool batches and invocation state

**Files:** `internal/core/tools.go`, `internal/core/contracts.go`, `internal/core/types.go`, `internal/store/mysql/tools.go`, `schema.sql`, `tools_test.go`, `runtime.go`.
**Interfaces:** ToolInvocation {ID,TenantID,ConversationID,RunID,AttemptID,ToolCall,Position,State,StartAuthorized,Result}; ToolResult {Stdout,Stderr,ExitCode,TimedOut,Canceled,Truncated,TotalBytes,ArtifactIDs,Error}. Store adds CommitToolBatch(ctx,Lease,Attempt,ModelResponse,[]ToolDefinition) error; PendingTools(ctx,Lease) ([]ToolInvocation,error); AuthorizeToolStart(ctx,Lease,invocationID) error; CommitToolResult(ctx,Lease,invocationID,ToolResult) error. ModelStepCount persisted separately from AttemptCount; each step has MaxAttempts request attempts, MaxSteps total completed model steps. Frozen tool declarations retained in request_json.
- [ ] RED: tests for complete batch paired history, recovering pending intent, stale commits, repeated result collection and needs_attention blocking. Run `go test ./internal/store/mysql`, expected missing methods.
- [ ] Implement transactional assistant+intent commit, invocation state, output+tool-message commit and events; terminal tool results never overwrite. Tool messages preserve invocation call IDs.
- [ ] GREEN: real MySQL `go test -race ./...`; commit `feat: persist tool batches and recoverable invocations`.

## Task 2: Docker adapter and bounded workspace tools

**Files:** `internal/environment/docker.go`, `files.go`, `docker_test.go`, `integration_test.go`, `images/executor/Dockerfile`, `internal/config/config.go`, config tests.
**Interfaces:** Environment interface Execute(ctx,ToolInvocation,ExecutionConfig) (ToolResult,error), Inspect/Cancel; classified UnknownExecution error. Execute inspects stable container name; only starts a never-started created container. A missing container after StartAuthorized is ambiguous and must not be re-created. All file/shell operations share this path, not host shell.
Config adds tenant execution image+digest, network none/default/custom, CPU millis/memoryMiB/PIDs, UID/GID, timeout, explicit CLI env references and read-only CLI mounts restricted at startup. Workspaces use a task-owned data root and hashed tenant/conversation names. Supported tools: shell, read_file, write_file, edit_file, publish_artifact. Paths relative to workspace; Python helper uses descriptor-relative traversal with O_NOFOLLOW and regular-file checks. Output bounded, full logs retained in the task container; oversized output becomes an immutable artifact.
- [ ] RED: Engine HTTP fixture checks stable names/labels, resource policy, never restart exited tasks, ambiguous missing task, cancellation; file helper tests reject symlink and traversal. Expected missing implementation.
- [ ] Implement Unix-socket Engine client, exact container labels+request digest, bounded logs, separate create/start confirmation and cancellation. User cancellation stops; process shutdown only detaches.
- [ ] GREEN: fixtures + real Docker integration when runtime available. Explicitly skip with reason only when unavailable; do not call fixture validation real Docker. Commit `feat: execute CLI scripts and files in recoverable Docker tasks`.

## Task 3: Multi-step Agent tool loop and recovery

**Files:** `internal/agent/runtime.go`, `tools.go`, runtime tests, `cmd/cclow/main.go`.
**Interfaces:** Runtime options accept a ToolExecutor with Definitions(config) and Execute(ctx,invocation,config); runtime consumes the Store methods from Task 1 and Environment adapter from Task 2. Reconstruct history after committed results and before each new model step; on recovery settle pending tools before another model request. Tool protocol validation precedes every commit.
- [ ] RED: generate script -> write -> execute CLI fixture -> correct a nonzero exit -> publish -> final answer; two instances never duplicate an invocation; shutdown while executing -> recover existing result; ambiguous cancellation blocks next input. Expected first-step tool unavailable.
- [ ] Implement serial tool dispatch with persisted authorization, lease checks, total run deadline, model steps and retry budgets; parameter/nonzero exit errors are bounded tool results; unknown side effects transition needs_attention.
- [ ] GREEN: real MySQL fixtures + Docker acceptance; commit `feat: advance agent tool steps and recover existing executions`.

## Task 4: Immutable artifacts and authenticated downloads

**Files:** `internal/artifact/local.go`, `internal/store/mysql/artifacts.go`, `internal/httpapi/files.go`, tests, docs/api/openapi.json, README/config.example/implementation-status.
**Interfaces:** ArtifactStore.Put(ctx,scope,filename,reader) immutable checksum-backed bytes; metadata persisted tenant+conversation+run. Authenticated GET /v1/artifacts, /v1/artifacts/{id}, /content (Range support). Public DTO never leaks host paths. File input uploads follow a later dedicated task; current tool output artifacts are usable immediately.
- [ ] RED: artifact from container output can be downloaded by owner only; symlink/source mutation cannot change published bytes; Range matches original and invalid IDs leak nothing. Expected missing API.
- [ ] Implement safe immutable import, metadata/query and scope-constrained HTTP delivery. Update info and contract to actual capabilities.
- [ ] GREEN: `go test -race ./...`, `go vet ./...`, `go build ./cmd/cclow`, real Docker generated-script acceptance. Commit `feat: publish immutable tool artifacts and downloads`; independent whole-branch review.

## Scope notes

Batch 3 owns Skill discovery and token compaction; batch 4 owns MCP and retrieval; batch 5 owns channels/delivery; batch 6 owns cron/config APIs and input-file lifecycle. These remain authorized requirements. Unattended execution is already authorized; continue on the same isolated feature branch without another approval prompt.
