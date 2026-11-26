# 实现状态

六批功能已实现。131 项设计接口与实际 Hertz 路由、OpenAPI 通过契约测试逐项核对。使用方式见[部署与使用指南](operations.md)，结构和目标见[架构设计](superpowers/specs/2026-11-26-cclow-agent-core-design.md)。

已具备：

- Go/Hertz 模块化单体、MySQL 持久状态、同会话 FIFO、租约恢复、有限模型重试、SSE/快照和显式取消。
- 标准运行时传输为 HTTP API + SSE，支持持久事件游标重放；中文接入指南、事件 Schema 和 curl 流程见 [HTTP/SSE 接入](http-sse-integration.md)。
- 自定义模型端点/Key、加密秘密、配置版本/CAS、P/T/A 用途凭证、稳定主体和预留用户身份接口。
- Docker / 显式启用的 local 本机 CLI、动态脚本、文件/产物、声明式 JSON 进程工具、未知执行核对与明确授权重试。
- Skill 内容快照/按需读取、完整工具组上下文预算、自动/手动压缩。
- 官方 SDK 的本地/远程 MCP、声明冻结和 Schema 校验、外部只读检索及来源证据。
- 飞书明文/加密回调、私聊/群聊/话题上下文、签名 Webhook、事务 outbox、分段投递与重投。
- 输入文件生命周期、工作区/执行诊断、Cron/interval、持久异步检查、共享容量限制、CORS 和低基数运维指标。
- React/TypeScript 聊天与配置页面，构建后可由 Go 托管；新版控制台和项目调试工作台仍是静态可点击原型。

实际限制：

- 没有用户登录/RBAC、审批产品、知识索引或浏览器操作；业务权限由 CLI / 外部工具实现。
- 平台公共模型共享尚未落地，实际模型资源仍按租户管理；应用 WebSocket 和 Web/Core 独立进程也尚未实现。
- local 按项目/会话管理文件夹，不提供操作系统级的租户隔离；默认部署只启用 Docker，不因 Docker 不可用自动回退本机。
- 不保证模型计费或任意外部业务操作 exactly-once；不确定工具执行停在 needs_attention，不能自动重放。
- SSE delta 不持久化；摘要保留原始历史；默认 token 估算保守，不能容纳的单组输入/工具结果会明确失败。
- 配置首次登记后以数据库版本为准；Secret 在调用时解析；主密钥必须持久备份。
- 默认全局 20 活跃 Run，由 SQL 在进程间共享；不是跨机器容器调度或高规模控制平面。
- 输入文件、工作区、容器和产物暂不自动清理；升级既有列需要后续显式迁移方案。
- OpenAI Responses 普通对话及工具调用已完成真实端点验收；飞书、MCP 和检索主要使用受控协议服务验证。具体业务机器人仍需部署凭证与端到端联调；MySQL、Hertz TCP、Docker 和 local 进程有真实依赖验收。

每批审查与自主决定记录见 [reviews](reviews/)。完整可复现验收命令是 `scripts/acceptance.sh`；普通 go test 在缺少环境变量时会跳过真实依赖测试。
