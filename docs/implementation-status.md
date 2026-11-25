# 实现状态

当前交付第一批：持久化对话服务。设计文档的 131 项接口是完整目标，实际可用接口以 `/openapi.json` 和 `/v1/info` 为准。

已实现：

- Hertz HTTP；配置文件管理租户、模型、Agent、API Binding 和应用 Key。
- 自定义 OpenAI Chat Completions 兼容端点、环境变量 Key、模型参数；首个目标供应商为 DeepSeek。
- MySQL 持久化会话、异步 Run、幂等记录、消息、事件、模型尝试和配置快照。
- 同会话串行、跨会话有限并发、租约续期与失效接管、有限模型重试、取消和服务退出恢复。
- 应用 Key 映射租户与稳定服务主体；可限制 Agent / Binding；保留用户身份接口。
- JSON 事件重放、SSE 瞬态输出、快照、分页和 Problem Details。

当前约束：

- 仅接收文本；尚未提供文件上传、工具执行、上下文压缩、Skills、MCP、知识检索、飞书/Webhook、Cron 和配置管理 CRUD。
- 配置从文件读取，修改后重启；已排队的 Run 使用提交时冻结的配置。
- 幂等记录暂不自动清理；单机默认 20 并发，多个服务进程各自计算并发上限。
- SSE 瞬态 delta 不持久化，慢客户端会被要求重连；最终内容以消息和快照为准。
- 模型中断可以在新 attempt 中重新生成，不保证文本逐字延续，也不提供模型计费的 exactly-once 保证。
- 历史消息仍全部用于模型上下文；上下文压缩在第三批实现，长对话暂可能超出模型窗口。
- 公开 `/healthz`、`/readyz` 和 `/openapi.json`；生产环境由网关保护运维端点并终止 TLS。

验收使用真实 MySQL、真实 Hertz TCP HTTP 和受控模型 HTTP 服务，覆盖并发去重、FIFO、租户隔离、租约失效、重启恢复、截断模型流、取消、SSE 断线重连和慢订阅。真实 DeepSeek、飞书和 Docker 尚未联调。

后续批次依次接入执行环境与 CLI / 文件、Skill 与压缩、MCP 与知识检索、渠道与可靠投递、Cron 与配置 API。
