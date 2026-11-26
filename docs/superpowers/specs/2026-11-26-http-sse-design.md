# 标准 HTTP API 与 SSE 接入补齐

用户已选择 HTTP API + SSE，并要求直接开工。本批沿用 Hertz、MySQL 和现有异步 Run；在当前 `codex/agent-core` 分支实施。

## 目标与方案

对外调用采用 HTTP 命令和查询、SSE 事件订阅。发送输入、取消任务、配置修改均为 HTTP 请求；回答片段、工具状态和任务完成通过 SSE 接收。网页断线与 Run 的生命周期独立。对比 WebSocket，当前文字问答和巡检场景无需同一连接上的高频双向传输，因此先完善已有 SSE，不增加第二套传输。

保持现有 v1 路由、鉴权、幂等键和事件 ID。现有 `core.Event`、`core.Delta` 和 Runtime 不依赖 SSE；未来 WebSocket 可适配同一事件源。本批不实现 WebSocket、公共模型共享、新后台接口绑定或 Web/Core 进程拆分。

## 接入契约

- Bearer 应用 Key 从请求头传递；不放入 URL。浏览器使用 fetch 读取 SSE，以便携带 Authorization。
- 持久事件具有 `conversation_id:seq` ID，按会话单调排序。`Last-Event-ID` 或 `after_event_id` 表示排他恢复位置；同时提供时必须一致。重放可能重复，消费端按事件 ID 去重。
- `assistant.delta`、`assistant.reasoning_delta` 及 `stream.ready/error` 没有持久 ID；原始帧解析器不继承上一帧 ID。delta 是尽力推送，不保证断线补齐；最终以 `message.committed` 或快照为准。
- 快照的 `last_event_id` 是与该快照一致的边界。先加载快照，再从该位置订阅；需要完整事件审计的消费者应从自己的最后成功处理游标重放。
- 心跳约每 10 秒发送；反向代理关闭响应缓冲、配置足够长的读取超时。慢客户端可断开重连。关闭订阅不取消 Run，取消通过 HTTP 明确发起。
- 连接前错误使用 HTTP problem JSON；连接后错误使用 `stream.error`。客户端网络错误、408、429 和 5xx 退避重试；其他 4xx 显示错误并停止自动重试，更新连接配置或手动重载后再连接。

## 本批改动

1. SSE 解析器正确处理 LF、CRLF、CR 和跨字节 UTF-8；EOF 时不提交未由空行结束的帧。解析或消费回调抛错时取消底层 reader，释放旧连接。
2. 网页区分可重试和永久错误；快速反复断开的连接不因每次 HTTP 200 而重置退避。连接持续至少 10 秒才视为稳定并重置失败计数。非 SSE 响应及时释放 body。
3. 补齐面向上游的中文接入指南、curl 完整流程、事件类型与载荷 Schema，以及现状说明。通过真实 MySQL/Hertz 的续传与租户边界测试验证既有服务行为。

不改业务界面布局，不改配置/凭证归属，不需要数据库迁移或新增依赖。
