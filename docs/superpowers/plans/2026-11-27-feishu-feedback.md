# Feishu feedback implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give Feishu users immediate acknowledgement and clear processing feedback when their Run stops.
**Architecture:** Reuse transactional deliveries with a dedicated feedback claim lane and Worker. Keep transport, retries and feedback state outside the Agent loop.
**Tech Stack:** Go, MySQL, existing Feishu HTTP transport.
**Spec:** docs/superpowers/specs/2026-11-27-feishu-feedback-design.md

## Global Constraints

- HTTP callbacks and websocket events share the behavior; no new public runtime protocol.
- Existing tenant credentials, message deduplication and group mention policy remain authoritative.
- Receipt deadline 30 seconds; receipt attempts 2; per-call timeout 4 seconds; cleanup attempts 6.
- Feedback failures never fail Agent computation or permanently block answers.

## Review Focus

- A final Run commits before its acknowledgement finishes: cleanup waits for the receipt and obtains its stored reaction ID.
- A prior answer is retrying: a new receipt is still claimed independently.
- A create response is lost: cleanup may recover only this app's Typing reaction, never a user's reaction.
- A private-message retry arrives under a new event envelope: one Run and one receipt.
- Permission missing, expired tokens, cancellation and process restart remain bounded and recoverable.

### Task 1: Durable feedback lifecycle and transport

**Files:** internal/core/delivery.go; internal/store/mysql/{commands,delivery_outbox,delivery_worker,feishu_feedback}.go; internal/delivery/{worker,feishu,feishu_feedback}.go; cmd/cclow/main.go; related tests.
**Interfaces:** Produce core.FeishuFeedbackStore.ClaimFeishuFeedback(ctx, owner, ttl); delivery.NewFeishuFeedbackWorker; internal delivery event constants and persisted reaction ID. Consume existing SubmitRun, CompleteDelivery, terminal enqueueDelivery and Feishu token resolver.

- [x] Write failing transport and MySQL tests for acknowledgement, fallback, cleanup, deduplication and independent claim lane.
- [x] Run new tests and verify failures reflect absent feedback behavior.
- [x] Implement feedback outbox, bounded dedicated Worker, reaction transport/fallback/recovery and lifecycle cleanup.
- [x] Run focused tests with isolated MySQL, then full Go race suite and vet.
- [x] Update Feishu setup instructions; run frontend tests/build if changed.
- [x] Commit implementation and record verification.

### Task 2: Review and local rollout

**Files:** task-owned verification artifacts; existing local preview binaries.
**Interfaces:** Consume verified feature from Task 1; preserve original user's docs and running legacy/demo services.

- [x] Request one fresh branch review and resolve important findings with regression tests.
- [ ] Merge into local codex/agent-core; build and restart current Core preview only.
- [ ] Verify health, current Feishu connection and new feedback worker without sending unsolicited messages.
- [ ] Report implemented behavior and live-test boundary.
