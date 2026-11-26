# OpenAI Responses Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox syntax for tracking. Execute inline under the user's existing direct-implementation authorization.

**Goal:** Official GPT-6.1 Sol works with the existing Agent loop and console.

**Architecture:** Add a Responses transport behind ModelProvider, and private opaque state to the existing message persistence. Preserve the current chat transport.

**Tech Stack:** Go net/http, MySQL JSON, existing React/TypeScript console; no new dependencies.

**Spec:** docs/superpowers/specs/2026-11-26-openai-responses-design.md

## Global Constraints

- Work in the current checkout on codex/agent-core; do not merge master.
- Preserve tenant isolation, managed credentials, and existing DeepSeek behavior.
- Do not expose opaque state or reasoning in public events, messages or diagnostics.
- No official API call without user-supplied credentials; never print credentials.

## Review Focus

- Completed function calls must preserve reasoning order and call_id after restart.
- Partial/invalid streams must not authorize tool execution.
- Switching endpoint/model/profile must not replay the previous provider's opaque state.
- Responses optional tool fields must retain their existing schema meaning.
- A reasoning model connectivity check must not be limited to 64 output tokens.

### Task 1: Responses adapter and durable state

**Files:** internal/model/responses.go, internal/model/responses_test.go; internal/model/openai.go; internal/core/types.go; internal/config/config.go and tests; internal/context/builder.go and tests; internal/store/mysql/runtime.go, queries.go, tools.go and tests; internal/control/checks.go and tests.

**Interfaces:** Existing Generate contract; add ModelState json.RawMessage on internal message/request/response types, excluded from public serialization. Persist via an internal persistedMessage wrapper.

- [x] Write HTTP fixture tests for POST /v1/responses, max_output_tokens, streaming text, flat tools with strict:false and sanitized errors; run `go test ./internal/model -run Responses -count=1` and observe missing protocol failures.
- [x] Implement protocol dispatch, bounded SSE parsing, authoritative completed output validation, ordered state replay scoped to config, error/cancellation handling. Add config acceptance and parameter protection tests.
- [x] Write and run failing MySQL recovery/privacy and context projection tests, implement state persistence/projection and conservative budget accounting.
- [x] Verify connectivity checks retain Responses output budget, while chat check behavior stays compatible.
- [x] Run `go test ./internal/model ./internal/config ./internal/context` and full acceptance with MySQL/Docker. Expected PASS. Commit backend change.

### Task 2: Console support and release

**Files:** web/src/SchemaFields.tsx; web/src/ResourceForm.tsx and relevant tests; web/README.md; docs/operations.md; review record.

**Interfaces:** Consumes Task 1 protocol openai_responses; keep existing model schema shape and credential workflow.

- [x] Write console test selecting Responses and saving an official model configuration; run frontend test, observe failure before option exists.
- [x] Add protocol option and concise field guidance, document exact Sol settings and agent binding steps.
- [x] Run frontend tests/build and full acceptance. Expected PASS. Obtain fresh focused review and address important findings with regression tests.
- [x] Build and restart the authorized local preview service, verify readiness and served assets. Commit/push feature branch. Record limits of live provider verification.
