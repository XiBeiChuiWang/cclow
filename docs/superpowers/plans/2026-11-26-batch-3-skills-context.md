# Batch 3: Skills and Bounded Context Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Load versioned Skills on demand and keep long conversations usable through transactional automatic/manual context compaction without deleting history.

**Architecture:** File-configured Skill packages are copied to immutable snapshots; Run configuration freezes package metadata and hashes. A tool router combines read-only Skill resources with the existing execution adapter. A ContextBuilder selects valid complete history groups, budgets fixed content and recent history, and requests a summary of old groups. MySQL commits summary boundaries under the conversation lease. Manual compaction is queued as a maintenance Run with a public Operation resource, sharing the same FIFO/lease and cancellation rules.

**Tech Stack:** Existing Go/Hertz/MySQL, go.yaml.in/yaml/v3 v3.0.6 (verified module metadata); existing ModelProvider and Docker boundary.

**Spec:** `docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md` §§7.3, 8, 9.7 and 18.12.

## Global Constraints

- Raw messages/events, invocation state, identity and permissions are never replaced by summaries.
- Skill metadata is initially visible; body/resources are read on demand. Skill scripts execute only through the Docker tools.
- Pin Skill version + resource hashes per Run; changes affect later Runs. Same names require explicit alias/override.
- Context boundaries never split an assistant tool call from its complete result set. Pending tools must settle first.
- Count system prompt, Skill catalog, tool declarations, output reserve and safety margin. TokenCounter is replaceable; default counts bytes conservatively.
- Summary generation/commit is bounded, cancellable, fenced and conflict-checked; failure preserves the previous context projection.
- Ordinary text, metadata and Skills never replace host permissions or structural task state.

## Review Focus

- Skill directory changes after submission or cross-tenant path traversal: old Run reads the pinned snapshot only (Task 1).
- Model summary fails, truncates, is canceled or is too large: original summary/boundary stay unchanged (Tasks 2–3).
- Tool group alone exceeds available budget: bounded projection or explicit error, no orphan tool messages (Tasks 2–3).
- Queued user input arrives during compaction: input stays invisible and cannot change the summarized history boundary (Tasks 2–3).
- Manual maintenance waits behind a long tool and survives restart: FIFO and cancellation apply, without an extra user message or a fake assistant answer (Tasks 3–4).

## Task 1: Immutable Skill snapshots and a unified tool router

**Files:** `internal/core/skills.go`, `internal/skills/registry.go`, `internal/skills/tools.go`, `internal/tools/router.go`, config/host updates and tests.
**Interfaces:** SkillSource {Path,Alias,Override}; SkillPackage {Name,Description,Version,Files map[path]sha256}; Registry.Snapshot(defaultSources,tenantSources) ([]SkillPackage,error), Execute skill_read with {skill,path,offset,limit}. Config.PrepareSkills snapshots configured platform/tenant packages into data_root/skills; Config.Resolve freezes selected Agent skill_names. Router implements core.ToolExecutor and rejects duplicate tool names.
- [ ] RED: load YAML metadata, lazy body, relative reference, source mutation after snapshot, tenant-only packages, alias/explicit override, symlink/traversal rejection. Run `go test ./internal/skills ./internal/tools` expecting missing implementation.
- [ ] Implement managed immutable package snapshots (256 files / 8 MiB total / 1 MiB file), bounded reads (16 KiB page), checksums and pure read-only recovery. No Skill script is executed by the loader.
- [ ] GREEN: full real MySQL/Docker `go test -race ./...`; commit `feat: load immutable tenant Skills on demand`.

## Task 2: Context budgets and transactional summary records

**Files:** `internal/core/context.go`, `internal/context/builder.go`, `internal/store/mysql/context.go`, schema/config updates and tests.
**Interfaces:** ContextPolicy {TriggerRatio,KeepRecentTokens,SummaryTokens,SafetyTokens,MaxCompactions}; ContextState {Messages,Compaction,LastMessageSeq}; Compaction {ID,RunID,Summary,CoveredUntilSeq,FirstKeptSeq,BaseCompactionID,SourceConfigVersion,ModelAttemptID,StrategyVersion,Usage}. Store.ContextState(ctx,Lease), CommitCompaction(ctx,Lease,Compaction,ModelResponse,expectedLastSeq) error; summaries append-only and tenant-scoped. Builder.Plan(config,state,tools,force) returns complete request or a bounded compaction plan. TokenCounter.Count(string) int is injectable.
- [ ] RED: budget fixed+tools+output, huge current input, preserving complete tool groups, successive summaries, current input exclusion from queued requests, canceled/conflicting/stale summary commits. Run package tests expecting missing implementation.
- [ ] Implement conservative accounting, valid group selection, bounded tool projections with original artifact refs, context policy defaults and summary schema. Persist summary + boundary + usage + event atomically; history reads after the latest covered boundary.
- [ ] GREEN: full `go test -race ./...`; commit `feat: budget context and persist atomic compaction boundaries`.

## Task 3: Automatic compaction and overflow handling

**Files:** agent runtime/context files, model/openai error classification, store model-attempt handling, tests.
**Interfaces:** Runtime builds every model request through ContextBuilder; summary request Purpose=compaction uses separate persisted attempt/count budget. Provider overflow code MODEL_CONTEXT_OVERFLOW may trigger one forced replan, bounded by MaxCompactions. Summary includes goal, constraints, decisions, completed/remaining work, files, sources, uncertainties and prior summary.
- [ ] RED: small window multi-run conversation compacts and retains all raw history; tool loop compacts after results; failing/canceled/truncated summary leaves prior boundary; one overflow recovery only; fixed-content overflow fails explicitly. Expected context-limit failure or missing summary.
- [ ] Implement bounded summarization through ModelProvider, persist attempts/usage, validate summary size, lease/base/history checks, rebuild request after commit. Respect existing user cancel/shutdown distinctions.
- [ ] GREEN: real MySQL/Docker suite; commit `feat: compact long agent contexts before model requests`.

## Task 4: Queued manual compaction and operation APIs

**Files:** store/operations.go, core operations, HTTP compactions/operations, OpenAPI/docs/examples/tests.
**Interfaces:** SubmitCompaction(ctx,Principal,conversationID,focus,key,AgentConfig) (Operation,bool,error); GetOperation/ListOperations, GetCompaction/ListCompactions. Maintenance Run trigger=compaction owns conversation lease and has no user/assistant message. POST /conversations/{id}/compactions ->202 Operation; GET same/list/id; GET /operations/{id}; GET /operations; POST /operations/{id}/cancellations. Authorization is inherited from target conversation, not an untrusted body identity.
- [ ] RED: maintenance FIFO after a blocked provider; restart pending operation; idempotency and cross-tenant 404; manual focus; cancellation before commit. Expected missing API.
- [ ] Implement durable queued operation plus internal Run, terminal status/result reconciliation, explicit operation cancellation and complete contract. A compaction committed before a process loss must not be repeated on recovery.
- [ ] GREEN: `go test -race ./...`, `go vet ./...`, `go build ./cmd/cclow`; commit `feat: expose queued context maintenance operations`; independent whole-branch review.

## Scope

MCP/retrieval are batch 4, Feishu/Webhook/delivery batch 5, Cron/configuration/input-file lifecycle/dispositions and final capacity batch 6. All remain in the authorized scope. Continue unattended on codex/agent-core.
