# Feishu WebSocket backend (Task 5)

`core.FeishuConfig.Mode` JSON `mode`: `websocket` or `webhook`; omitted/empty preserves webhook. websocket needs app_id/app_secret_env, verification_token_env/encrypt_key_env are optional (HTTP ingress explicitly rejects socket-mode bindings). One socket binding per App, even within a tenant.

Host: `connections := channel.NewFeishuConnections(store, liveConfig, manager.Secrets, channel.FeishuConnectionOptions{})`; `connections.Start(ctx)`; `connections.Close(shutdownCtx) error`. Config Source is polled every 2s; create/update/disable/secret rotation is applied without restart. Official pinned Go SDK v3.14.0 handles reconnect. Persisted per-App lease (15s/renew5s) prevents multiple active owners; callbacks are fenced before using existing queue/message dedup pipeline. No business processing runs inline; SDK ack follows durable queue acceptance.

Admin standalone handler `(*adminAPI).feishuConnectionStatus` (root registers wrapped GET `/admin/v1/tenants/:tenant_id/channel-bindings/:resource_id/connection`). Response `{tenant_id,binding_id,app_id,mode,status,updated_at?,last_event_at?,error_code?}`. Status: connecting/connected/reconnecting/error/disconnected/disabled/webhook. SDK errors never serialize raw credentials/URLs. Owner/epoch/lease metadata are private.

Manager options: PollInterval and LeaseDuration for lifecycle tuning; defaults 2s/15s. Configuration/APIBase supplies official SDK endpoint-discovery domain; tests use a loopback HTTP+WebSocket protocol fixture. No user-controlled arbitrary WS endpoint field is added.

`bot_open_id` is optional for websocket (advanced override). For mention-only groups the backend discovers bot identity with the official tenant token and `/open-apis/bot/v3/info`, then keeps the identity only in memory for the shared normalizer. Discovery failure reports `BOT_IDENTITY_UNAVAILABLE` and retries; tokens are never written to configuration/Run snapshots. Credential value changes (managed secret rotation or environment replacement) cause a live reconnect.
