# Task 5 — Feishu WebSocket lifecycle

Implemented and verified. Root owns host/admin route wiring, UI and API documentation; this commit includes only transport/lease/status/config/dependencies/tests and this report.

## Behavior

- Explicit `FeishuConfig.mode=websocket|webhook`; omitted/empty remains legacy webhook. Websocket accepts AppID/AppSecret without verification token/encrypt key. HTTP callback ingress rejects websocket-mode bindings; legacy signature/challenge behavior remains.
- Official `github.com/larksuite/oapi-sdk-go/v3 v3.14.0` `ws.Client`, with context-aware Start/Close, reconnect and ready/reconnect/error hooks. SDK raw diagnostics are suppressed; only fixed safe status/error codes persist. No app secrets, tenant tokens or payloads enter logs.
- Per-App durable MySQL lease, epoch fencing, renewal and shutdown release. Only the active owner queues events; stale callbacks/completion/release cannot overwrite another owner. Message enqueue executes under the lease fence and uses existing CreateConversation/SubmitRun idempotency keys. SDK ACK follows durable queue acceptance, without waiting for business execution.
- Managed source polling defaults 2 seconds; enabled bindings/config edits/credential rotations reconnect, disable closes connections without restart. Service continues existing p2p/group/thread/mention filtering, trusted Feishu identity and private/group CredentialContext through one extracted normalizer.
- BotOpenID is optional for new websocket onboarding. For mention-only groups, official SDK tenant token + bot-info discovery retrieves bot identity into memory. No dynamic token or discovered config is persisted into Run snapshots. Failure surfaces BOT_IDENTITY_UNAVAILABLE and retries. Legacy webhook mention configuration unchanged.
- Tenant-scoped admin connection status handler `a.feishuConnectionStatus`, registered by root at GET `/admin/v1/tenants/:tenant_id/channel-bindings/:resource_id/connection`; reports connecting/connected/reconnecting/error/disconnected/disabled/webhook and last accepted-event time. Owner/lease/epoch remain private.

## Contracts

Early host/API contract committed at `data/capability-management-2026-11-26/feishu-ws-contracts.md`.

```go
connections := channel.NewFeishuConnections(store, cfg, manager.Secrets, channel.FeishuConnectionOptions{})
connections.Start(ctx)
connections.Close(shutdownCtx)
```

`cfg.Source=manager.Source` supplies managed changes. Options PollInterval defaults 2s, LeaseDuration defaults 15s; renewal runs at one third of lease duration. No new arbitrary WebSocket URL field; SDK endpoint discovery uses configured Feishu APIBase.

## RED and GREEN

Logs local under `data/capability-management-2026-11-26/`:
- task-5-config-red.log: `FeishuConfig.Mode undefined`; then config transport validation GREEN.
- task-5-lease-red.log: expected undefined lease methods; then real MySQL exclusive owner/takeover/stale callback/renew/release fencing GREEN.
- task-5-ws-red.log: expected undefined NewFeishuConnections/options; then actual official SDK HTTP endpoint discovery + binary protobuf WebSocket gateway fixture GREEN.
- HTTP status test initially expected 403 but received404 before root registered the route; passed after wiring.

Final verification:

`python3 data/runtime-admin-implementation-2026-11-26/with-mysql.py go test -race ./internal/channel ./internal/config ./internal/store/mysql ./internal/httpapi -run 'TestFeishuConnections|TestFeishuConnectionLease|TestFeishuConnectionStatus|TestFeishuWebsocket|TestFeishuChallenge' -count=1`

All four packages pass (task-5-final-green-v2.log). Actual protocol fixture covers successful ACK while Run is still queued, duplicate message with multiple event IDs, TCP disconnect and official SDK reconnect, live binding edit, live credential rotation, disabled config closing transport, two managers sharing one App lease, active-connection shutdown releasing lease, and legacy webhook opening no socket. Bot identity discovery and group mention handling occur through the protocol fixture. Admin-only/cross-tenant status and socket-mode rejection of public webhook ingress pass. Existing webhook challenge/signature/context mapping test passes.

`go test ./... -run '^$'`: every package compiles (task-5-compile.log). `go mod tidy` and owned `git diff --check` pass. Full stable Go race/frontend/acceptance suite is coordinator-owned and remains required before final delivery. Tests used only fresh temporary MySQL databases and loopback protocol gateways; no live database, credentials, real Feishu messages or account authorizations used.

## Primary sources

- Official SDK lifecycle docs/source: https://github.com/larksuite/oapi-sdk-go/tree/v3.14.0/ws
- Official v3.11 lifecycle fix discussion: https://github.com/larksuite/oapi-sdk-go/issues/231
- Official SDK bot discovery implementation: https://github.com/larksuite/oapi-sdk-go/blob/v3.14.0/channel/channel.go (bot/v3/info uses tenant token and returns bot.open_id).

## Operational limits

A partitioned process may retain its physical socket until SDK cancellation/heartbeat, but expired ownership cannot enqueue after a new epoch; lease fencing is the authority. Configuration polling means changes converge within the poll plus current short control I/O. Raw SDK logs remain disabled to avoid exposing tokens/URLs/payloads; UI receives fixed error codes and timestamps. SDK reconnect policy follows the official server-provided policy; the manager restarts terminal failures on subsequent polls.

## Review follow-up — event burst admission (P2 issue 7)

Confirmed the SDK launches a goroutine for each frame. Previously every callback opened a fenced transaction before waiting on the App row, allowing a 32-connection pool to fill with a holder plus blocked waiters while the holder needed another connection for managed configuration/queue work.

Added context-aware admission before `WithFeishuConnectionLease`/BeginTx: one in-flight callback per App and four in-flight callbacks across the connection manager. App admission precedes global admission, so a single App's queued frames cannot occupy global permits. Waiters consume no database connection, cancellation releases admission, and SQL fencing/message idempotency remain unchanged. Existing pool headroom remains available for nested configuration/queue queries and heartbeat/status work.

RED: `task-5-pool-red.log`, then fail-proof run `task-5-pool-red-final.log` with both gates removed: `TestFeishuConnectionsConcurrentBurstDoesNotExhaustDBPool` and `TestFeishuConnectionsManyAppsRetainDBPoolHeadroom` each receive first ACK code500. Both use the real official SDK binary WebSocket gateway and real private MySQL, with a managed configuration source that requires an additional DB connection. The source's first short snapshot pause lets the protocol burst fully arrive, reproducing the pool starvation deterministically.

GREEN after restoring gates:

`python3 data/runtime-admin-implementation-2026-11-26/with-mysql.py go test -race ./internal/channel ./internal/config ./internal/store/mysql ./internal/httpapi -run 'TestFeishuConnections|TestFeishuConnectionLease|TestFeishuConnectionStatus|TestFeishuWebsocket|TestFeishuChallenge' -count=1 -v`

Final `task-5-pool-final-race.log`: all four packages pass. Same-App burst: 40 distinct messages plus two duplicate envelopes ACK successfully in **1.425702375 seconds**, exactly 40 queued runs and one run per message. Distinct-App burst: 40 concurrent Apps ACK successfully in **733.747375 milliseconds**, exactly 40 queued runs. Every ACK must complete within three seconds. A second queued burst cancels and joins without hanging; existing duplicate/reconnect/config-change/disable/credential-rotation/shutdown, durable lease fencing and admin/webhook tests remain GREEN. Only WS implementation/test and this report changed in the follow-up; no store, route or host changes were needed.
