# cclow

使用 Go 和 MySQL 构建的轻量多租户 Agent 服务核心，每个 AI 应用作为独立租户接入。

项目目前处于设计阶段，尚未开始功能实现。首批验证场景为飞书机器人问答和 AI 文档站的网页对话。

## 设计方向

- 使用 Hertz 提供 HTTP 接口，模块化单体部署，明确分离计算、持久状态和执行环境。
- 支持自定义模型 Endpoint、API Key 和模型参数，首个模型适配为 DeepSeek。
- 接入 CLI、Skills、MCP 和外部知识检索服务。
- Agent 按需生成并执行脚本，读写工作文件并交付产物。
- 支持上下文压缩、长任务、定时触发和任务状态恢复。
- 提供飞书、Webhook、网页对话 API 和 SSE 接入能力。

## 架构设计

完整需求、模块边界、恢复语义、完整 HTTP 接口契约及实施阶段见[飞书架构设计文档（详细版）](https://insi-way.feishu.cn/docx/UKhDdcO6GoxjW5xdaP5cdsIlnKe)。第 18 章列出 131 项 HTTP 方法与路径，以及凭证、分页、幂等、错误和 SSE 约定。仓库保留[设计正文副本](docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md)。

默认分支为 `master`。
