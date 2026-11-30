# Batch 5: Channels and Reliable Delivery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Accept signed Webhook and Feishu events into the existing durable queue and deliver final outcomes independently with persistent retries.

**Architecture:** Channel configuration binds an ingress identity to one tenant/Agent. Protocol adapters normalize only verified events. Existing conversation mapping and transactional source deduplication create Runs; acknowledgment follows durable acceptance. Submission freezes an authorized output target in a separate run-target record. Terminal/pause transitions append a Delivery outbox record in the same transaction. A bounded worker owns delivery leases, sends Webhook or Feishu, and records every attempt/part without rerunning the Agent.

**Tech Stack:** Existing Go/Hertz/MySQL, standard HTTP/crypto. Feishu protocol verified against official open.feishu.cn docs and downloaded official larksuite/oapi-sdk-go/v3 v3.14.0 source (event/event.go, event/dispatcher, service/im/v1 models); SDK is reference, not an added dependency.

**Spec:** `docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md` §§11.2–11.3, 11.7, 11.9, 18.10 and 18.16.

## Global Constraints

- Public ingress binding IDs must be globally unambiguous; body fields cannot select a tenant/Agent or arbitrary callback URL.
- Standard Webhook signs timestamp + '.' + event_id + '.' + raw body using HMAC-SHA256, signature v1=hex, default window 300 seconds; key ID maps to configured tenant/binding secret reference.
- Feishu follows its protocol: verification token, optional encrypted body and signature, challenge, event ID deduplication, sender filtering and thread_id contexts.
- A private chat is one context, a group is one context, each explicit topic thread_id is independent; ordinary root_id alone does not imply a topic.
- Acknowledge accepted events only after input/dedup/Run commit. Queued input never enters another active Run's context.
- Run completion and Delivery creation commit together. Delivery success/failure is independent of Run status; first version sends final/pause outcomes only.
- Retries retain event ID and payload. Receiver deduplicates; this is at least once, not exactly once. No implicit Agent rerun.
- No real chats/messages or external business endpoints are contacted during acceptance tests.

## Review Focus

- Valid replay versus same event ID/different payload and cross-binding credentials must never create a second Run (Tasks 1,3,4).
- Crash after Run completion or after remote acceptance must leave a durable delivery that can retry independently (Tasks 1–2).
- Webhook redirects, retired destinations, malformed Retry-After and exhausted budgets must not leak credentials or silently drop results (Task 2).
- Feishu challenge/auth/encryption failures, bot echo, unrelated group mention and group/topic mapping must be distinct (Task 4).
- Long Unicode replies, partial multipart success, restarts and stale senders must preserve part identity/order and attempt history (Tasks 1–2,4).

## Task 1: Authorized targets and transactional delivery outbox

**Files:** core/delivery.go, config/channels.go, store/mysql/deliveries.go + schema, commands/runtime hooks, operations generalization, tests.
**Interfaces:** WebhookEndpoint {ID,URL,SigningKeyID,SigningKeyEnv,Disabled,MaxAttempts}; WebhookIngress {Keys map[keyID]envRef}; FeishuConfig {AppID,AppSecretEnv,VerificationTokenEnv,EncryptKeyEnv,TenantKey,BotOpenID,GroupPolicy,APIBase}; Binding {Webhook,Feishu,AllowedOutputIDs,DefaultOutputID}; tenant WebhookEndpoints. CreateRun adds delivery_endpoint_id plus json-hidden trusted ReplyTarget/TriggerType. Store freezes a validated DeliveryTarget (URL/config and verified origin reply route) with the Run. core.DeliveryStore: Get/ListDelivery, ListDeliveryAttempts, ClaimDelivery(owner,lease), CompleteDelivery(claim,outcome), Redeliver(principal,id,key). Delivery includes stable EventID/Payload, per-part cursor, total attempts, consecutive failures, next_attempt_at/status/error; private target/lease remain internal. Generic async_operations table supports delivery Operations without synthetic Agent Runs; existing compaction operations retain their authoritative Run.
- [ ] RED: final commit produces one Delivery; queued cancel/pause also produces outcome; reopened store retains payload/target; cross-tenant access denied; unique claim, expired lease/stale acknowledgment rejected; multipart cursor/failed budget; no maintenance delivery. Expected missing types/behavior.
- [ ] Implement immutable run-target snapshots, outbox transaction hooks, bounded claims with per-conversation delivery ordering, attempts and generic async operation records. Endpoint disabling is checked by worker against live config; snapshots retain URL for already created deliveries.
- [ ] GREEN: real MySQL/Docker full race suite; commit `feat: persist reliable outcome deliveries with fenced attempts`.

## Task 2: Signed outbound Webhook worker and delivery APIs

**Files:** internal/delivery/worker.go/webhook.go, httpapi/deliveries.go, host wiring, OpenAPI/tests.
**Interfaces:** DeliverySender.Send(ctx,DeliveryClaim) (DeliveryOutcome,error); worker Poll/Close with max 1 sender initially, HTTP timeout 15s below 30s lease. Outcome includes safe status/remoteID/retry-after, never raw headers/body. GET /v1/deliveries[/id/attempts], POST /v1/deliveries/{id}/redeliveries ->202 Operation. Standard 2xx success; 408/429/5xx/network retry, other 4xx fail; bounded exponential backoff and Retry-After <=300s; redelivery retains EventID/Payload and history and never runs the model. Generic Operation cancellation rejects unsupported operations explicitly.
- [ ] RED: captured signed raw payload, same bytes/event ID across retry, failure then success across worker/store reopen, receiver accepted but connection lost, redirect no secret forwarding, disabled endpoint blocked, attempt exhaustion/manual redelivery idempotent and tenant scoped. Expected missing sender/API.
- [ ] Implement worker and bounded HTTP adapter, fenced attempt completion and persisted backoff. Populate final message text/artifact IDs at outbox creation. Expose safe target summary only.
- [ ] GREEN: full real MySQL/Docker race suite; commit `feat: deliver signed outcome webhooks with persistent retries`.

## Task 3: Signed Webhook ingress and normalized channel service

**Files:** internal/channel/service.go/webhook.go, httpapi ingress routes, config validation, tests/docs.
**Interfaces:** channel.Service.Accept(ctx,bindingID,Envelope) ->Run; resolves binding/tenant/Agent server-side, creates stable external-context mapping then transactional SubmitRun; input plus dedup/Run remain one transaction. Envelope {source_request_id,conversation_key,input,metadata}; Webhook verifier works on raw bytes before JSON, event header matches source_request_id. API conversations require api bindings; ingress cannot override system/config/identity or unregistered callback target.
- [ ] RED: signed valid submission and replay, changed semantic body conflict, wrong key/binding/timestamp/header/body rejected, concurrent duplicate events, two contexts and tenants isolated, database failure not acknowledged. Expected missing ingress route.
- [ ] Implement globally unique ingress binding lookup, strict envelope validation and existing queue reuse. No synchronous model call in HTTP ingress.
- [ ] GREEN: full race suite; commit `feat: accept scoped signed webhook events into durable Runs`.

## Task 4: Feishu receive/reply protocol and channel acceptance

**Files:** channel/feishu.go, delivery/feishu.go, protocol fixtures, HTTP acceptance, examples/docs/OpenAPI.
**Interfaces:** verified challenge returns challenge JSON; ordinary im.message.receive_v1 normalizes text from user sender, selected group policy, explicit app/optional tenant validation, chat/thread context and origin message reply route. Encrypt Key derives AES-256-CBC key via SHA256; signature checks original raw body; plaintext requires configured verification token. Outbound custom-app tenant_access_token/internal + im/v1/messages/{origin}/reply, text JSON nested in content string, stable per-part uuid (official dedup window 1 hour); token cache keyed by app/secret version with expires response. Unicode parts <=10,000 bytes and successful cursor advances atomically before next part.
- [ ] RED: plaintext and encrypted challenge/event, bad padding/signature/token/app/timestamp, bot echo ignored, mention-only group selection, group versus explicit topic contexts; controlled token/reply server checks origin/content/uuid/auth; long Unicode multipart partial failure/restart; end-to-end receive→Run→outbox→reply without real credentials. Expected missing adapter.
- [ ] Implement conservative final-text replies, bounded token cache/HTTP responses, safe error classification and rate/backoff behavior. Preserve original protocol references in documentation. No user identity/RBAC/approval product.
- [ ] GREEN: full real MySQL/Docker `go test -race ./...`, `go vet ./...`, `go build ./cmd/cclow`; commit `feat: connect Feishu bots with durable final replies`; independent batch review.

## Primary protocol references

- https://open.feishu.cn/document/server-docs/event-subscription-guide/event-subscription-configure-/encrypt-key-encryption-configuration-case
- https://open.feishu.cn/document/server-docs/im-v1/message/events/receive
- https://open.feishu.cn/document/server-docs/im-v1/message/intro
- https://open.feishu.cn/document/server-docs/im-v1/message/reply
- https://open.feishu.cn/document/server-docs/authentication-management/access-token/tenant_access_token_internal
- https://github.com/larksuite/oapi-sdk-go (v3.14.0 source inspected, protocol only)

Batch 6 still covers persistent Cron, configuration APIs, input files, explicit needs_attention resolution and final capacity/fault verification. Do not stop after this batch.
