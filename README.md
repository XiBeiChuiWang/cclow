# cclow

多租户 Agent 执行服务。每个项目可以配置多个 Agent，业务后端通过 HTTP 提交任务并通过 SSE 订阅。飞书长连接、平台管理页和调试工作台共用同一个持久任务引擎。

## 本地启动

需要 Go 1.26、Node.js、npm 和 Docker Compose。在项目根目录运行下面两条命令。

```sh
./scripts/setup-local.sh
go run ./cmd/cclow --demo
```

管理台默认在 [127.0.0.1:18080](http://127.0.0.1:18080)。管理员账号和密码在本机 `.env`，MySQL 用独立的 Docker 容器和持久卷，端口默认 13306。调试工作台可以直接试跑「演示项目」的「演示助手」。演示模型在本机生成固定格式的回答，无需供应商凭证。常规启动省略 `--demo`；仅运行 MySQL 迁移可用 `--migrate-only`。

接入真实服务时，在公共资源或项目内配置模型预设、型号和 API Key，然后新建 Agent。平台提供 OpenAI、DeepSeek、火山方舟 Seed 的 Responses 预设。 [DeepSeek Responses](https://api-docs.deepseek.com/api/create-response/) · [火山方舟模型列表](https://console.volcengine.com/ark/region%3Acn-beijing/docs/model-list)

飞书绑定直接填写自建应用的 App ID 和 App Secret。凭证会在保存时加密。启用绑定后，在飞书开放平台配置长连接事件订阅、为应用授权所需消息和表情权限并发布。处理中的表情附在原消息上，最终回复发出前会先清除表情。发消息后可以分别检查长连接、任务和投递状态。 [飞书消息与表情权限](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/reference/im-v1)

后台删除配置时保留已有运行记录和历史修订。删除正在被启用配置引用的资源前，先移除对应的绑定。

## 代码入口

| 要看什么 | 从这里开始 |
| --- | --- |
| 启动、模块装配和配置 | [cmd/cclow](cmd/cclow) |
| 领域对象和事务接口 | [internal/domain](internal/domain)、[internal/application](internal/application) |
| 会话执行、预算、压缩和恢复 | [internal/runtime](internal/runtime) |
| 队列、租约、运行记录和迁移 | [internal/adapters/mysql](internal/adapters/mysql) |
| HTTP、SSE、管理鉴权与 OpenAPI | [internal/adapters/httpapi](internal/adapters/httpapi) |
| Responses、Shell/CLI、Skill、MCP 和飞书 | [internal/adapters](internal/adapters) |
| 管理后台与调试工作台 | [web/src](web/src) |

Agent 的模型选择页同时配置上下文、输出、主模型调用、工具调用、执行时间和压缩预算。运行默认最多调用主模型 12 次（含重试）、执行 24 次工具，执行预算 300 秒。上下文上限默认 32,768，按模型窗口收紧；默认预留最多 4,096 输出及安全余量。输入达到可用预算的 75% 后尝试压缩，自动压缩每任务最多两次。模型、提示词和 Skill 从下一次模型调用读取当前版本；任务截止时间从首次领取起固定，人工确认的等待时间另计。

每个会话在本地数据目录拥有独立工作区。任务和已持久化的运行事实重启后保留。工具结果不确定时，管理员在运行记录中确认成功或失败，其余会话仍可执行。Shell 默认关闭。本地执行按会话组织文件和进程，Shell 可访问范围取决于宿主系统账号权限。

CLI 程序由部署人员安装到 `AGENT_CLI_ROOT/<软件>/<版本>/bin/<程序>`，默认 `.local/cli`。登记时检查实际程序报告的版本，默认参数 `--version`。配套 Skill 由部署人员放在 `AGENT_CLI_ROOT/skills/<目录标识>/SKILL.md`，可附带同目录参考文件；在公共 Skill 页加载和发布，再从 CLI 资源关联。Agent 只需选择 CLI。服务账号或个人账号由该 Agent 对该 CLI 的配置决定。当前可采用部署人员预授权的本地 Profile 或托管环境变量凭证，并记录可选到期时间。接入 CLI 专属的网页登录或刷新流程时，可替换 `CLIAccountResolver`。

## 接入与验证

- [三条代码导读](docs/walkthrough.md)
- [设计稿](docs/design.md)
- [HTTP、SSE 接入示例](docs/integration.md)
- [运行中的 OpenAPI](http://127.0.0.1:18080/openapi.json)
- 在本地运行 `./scripts/test.sh` 执行 Go 测试（含真实 MySQL 与竞态检测）、Go 静态检查以及前端测试和构建。默认使用本机独立的 `agentcore_test` 数据库，可通过 `AGENT_MYSQL_TEST_DSN` 覆盖。
