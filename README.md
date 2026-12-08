# cclow

多租户 Agent 执行服务。每个项目可以配置多个 Agent，业务后端通过 HTTP 提交任务并通过 SSE 订阅。飞书长连接、平台管理页和调试工作台共用同一个持久任务引擎。

## 本地启动

需要 Go 1.26、Node.js、npm、Docker Compose 和 OpenSSL。在项目根目录运行下面两条命令。

```sh
./scripts/setup-local.sh
go run ./cmd/cclow --demo
```

管理台默认在 [127.0.0.1:18080](http://127.0.0.1:18080)。管理员账号和密码在本机 `.env`，MySQL 用独立的 Docker 容器和持久卷，端口默认 13306。调试工作台可以直接试跑「演示项目」的「演示助手」。演示模型在本机生成固定格式的回答，无需供应商凭证。常规启动省略 `--demo`；仅运行 MySQL 迁移可用 `--migrate-only`。

首次初始化时可以用 `AGENT_DB_PORT=13316 ./scripts/setup-local.sh` 指定本机 MySQL 端口。已有 `.env` 时，修改映射端口需要同步修改文件内两个本地 DSN。前端开发可运行 `npm --prefix web run dev`，默认代理到本机 18080 端口，可用 `CCLOW_UPSTREAM` 覆盖。

接入真实服务时，在公共资源或项目内配置模型预设、型号和 API Key，然后新建 Agent。平台提供 OpenAI、DeepSeek、火山方舟 Seed 的 Responses 预设。 [DeepSeek Responses](https://api-docs.deepseek.com/api/create-response/) · [火山方舟模型列表](https://console.volcengine.com/ark/region%3Acn-beijing/docs/model-list)

飞书绑定直接填写自建应用的 App ID 和 App Secret。凭证会在保存时加密。启用绑定后，在飞书开放平台配置长连接事件订阅、为应用授权所需消息和表情权限并发布。处理中的表情附在原消息上，最终回复发出前会先清除表情。发消息后可以分别检查长连接、任务和投递状态。 [飞书消息与表情权限](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/reference/im-v1)

机器人用卡片回复原消息，卡片支持 Markdown。已发布的截图等图片会显示在卡片里，其他文件作为附件回复。发送产物需要给自建应用开通上传图片和文件的权限 `im:resource`。 [飞书消息资源接口](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/reference/im-v1)

飞书聊天中的工具结果无法核实时，默认暂停任务，等待管理员在运行记录中确认。可设置 `AGENT_FEISHU_STOP_ON_UNKNOWN_TOOL=true`，让聊天任务结束并在原消息下说明情况。运行记录会保留不确定的结果，用户可核对外部操作后再决定是否重试。

后台删除配置时保留已有运行记录和历史修订。删除正在被启用配置引用的资源前，先移除对应的绑定。

## 定时任务

在项目的「定时任务」页选择 Agent，填写指令、时间和时区。支持预览接下来三次触发、启停及试跑。正式触发和试跑的结果均可在后台查看，配置了飞书收件人时也会发送结果卡片。工具结果无法确认时，当前定时运行直接失败，保留调用记录，跳过余下的工具。开启失败通知时会发送失败卡片。机器人须有目标会话的发消息权限。 [飞书主动发消息](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/reference/im-v1/message/create?lang=en-US)

管理员可删除定时任务。删除后停止后续触发，已经生成的运行、触发记录和投递记录仍可追溯。

在 Agent 的 CLI 绑定里可选填「后台定时任务账号」。后台创建的计划和试运行使用该项目服务账号，留空就沿用 CLI 的「执行身份」。飞书会话及从飞书创建的计划继续使用原有身份规则。已配置的飞书机器人自动提供同名的 `lark-cli` 应用账号。运行时用机器人已有的 App Secret 获取应用令牌，只把短期令牌交给 CLI。停用机器人也会停用该账号。

能和机器人正常对话的人也可以直接说「每天上午 9 点在这里发一条早间提醒」，结果会发回当前私聊或群。私聊中新建的计划绑定发起人，CLI 配置为个人账号时使用发起人的授权，配置为服务账号时使用项目账号。群聊和后台创建的计划以项目服务身份执行。发起人可以在原会话暂停或恢复自己的计划。

服务恢复时跳过错过的触发点。已入队的任务和已登记的消息投递继续恢复。同一计划的每次触发都独立入队，已有运行仍在执行或待确认时，后续触发照常入队。后台可以分别查看任务和投递状态，重试已确认失败的投递。

## 项目用户和 CLI 个人授权

来自飞书渠道的已验证身份和业务应用传入的用户标识会登记到对应项目。项目的「用户」页可查看用户、授权的飞书或 GitHub 账号、权限范围和到期时间，也可以停用用户或撤销授权。个人凭证加密存储在 MySQL 中。

个人凭证到期时，执行器会尝试刷新。需要重新授权时，私聊计划会暂停并通过原私聊告知发起人。后台撤销授权会删除该连接的凭证，并暂停依赖它的私聊计划。发起人在原私聊重新授权后，可以说「恢复计划」并附上计划 ID。飞书计划必须保存可信创建人，个人凭证必须关联当前项目用户。

## 部署到另一台机器

### Docker 部署

部署镜像包含 cclow、管理台、飞书 CLI 和 GitHub CLI。Dockerfile 从官方 Release 下载目标架构的 CLI 并校验 SHA-256，支持 Linux amd64 和 arm64。部署 Compose 将 MySQL 和 cclow 数据分别放在持久卷中，MySQL 仅在 Compose 网络内访问。 [飞书 CLI Releases](https://github.com/larksuite/cli/releases) · [GitHub CLI Releases](https://github.com/cli/cli/releases)

复制 `.env.deploy.example` 为 `.env.deploy`，按文件说明生成并填入三个密码和一个主加密密钥。在有源码的机器上构建并启动。

```sh
docker compose --env-file .env.deploy -f compose.deploy.yaml up -d --build --wait
```

默认监听服务器的 `127.0.0.1:18080`。通过 HTTPS 反代提供远程访问时设置 `AGENT_SECURE_COOKIE=true`，并保留浏览器访问的 `Host`。

需要按域名选择 HTTPS 代理时，同时设置 `AGENT_HTTPS_PROXY_URL` 和 `AGENT_HTTPS_PROXY_HOSTS`。后者使用逗号分隔的完整域名。启用后，cclow 的 HTTP 客户端仅对列出的 HTTPS 域名使用代理，其余请求直连。省略这两项时，客户端沿用标准 HTTP 代理环境变量。CLI 子进程沿用自己的代理环境变量。

多台服务器部署时，可以在构建机生成多架构镜像并上传到自己的镜像仓库。把示例中的镜像地址和标签换成实际地址。

```sh
docker buildx build --platform linux/amd64,linux/arm64 \
  --tag registry.example.com/team/cclow:2026-12-07 --push .
```

部署服务器准备 `compose.deploy.yaml` 和 `.env.deploy` 即可。在 `.env.deploy` 中将 `CCLOW_IMAGE` 设为已发布的镜像标签，然后执行以下命令。 [Docker 多架构构建](https://docs.docker.com/build/building/multi-platform/)

```sh
docker compose --env-file .env.deploy -f compose.deploy.yaml pull
docker compose --env-file .env.deploy -f compose.deploy.yaml up -d --no-build --wait
```

迁移已有部署时，同时恢复 MySQL 和 cclow 的持久数据，沿用原 `AGENT_MASTER_KEY`。容器用 UID/GID `10001:10001` 读取和写入数据卷。初次部署时，在「公共资源」登记 CLI 并按需绑定配套 Skill。已有配置使用相同资源 ID 和入口路径时可以继续使用。

| 公共 CLI ID | 默认软件版本 | 登记入口 |
| --- | --- | --- |
| `lark-cli` | `1.0.100` | `lark-cli/1.0.100/bin/lark-cli` |
| `gh` | `2.106.1` | `gh/2.106.1/bin/gh` |

#### 更新 CLI 版本

将旧版和新版一起传给构建参数，空格分隔，版本号省略前导 `v`。本地 Compose 构建在 `.env.deploy` 中设置 `LARK_CLI_VERSIONS` 和 `GH_VERSIONS`。集中发镜像时可直接传给 Buildx，例如将旧版一起保留在过渡镜像中。

```sh
docker buildx build --platform linux/amd64,linux/arm64 \
  --build-arg 'LARK_CLI_VERSIONS=1.0.99 1.0.100' \
  --build-arg 'GH_VERSIONS=2.106.0 2.106.1' \
  --tag registry.example.com/team/cclow:2026-12-07-cli --push .
```

各节点先切换到包含两个版本的镜像，再在「公共资源」编辑原 CLI 的软件版本和入口，保存时会检查新二进制实际报告的版本。沿用资源 ID 可以保留 Agent 绑定和个人账号关联。需要回滚时可把同一资源的版本和入口切回旧版。清理旧版本前，先确认仍在运行或等待恢复的任务无需启动旧版，且当前配置已经切换。

### 二进制部署

用 `go build -o cclow ./cmd/cclow` 构建服务，用 `npm --prefix web ci` 和 `npm --prefix web run build` 生成控制台。按目标机器的系统和架构准备二进制、控制台构建产物以及已启用的 CLI 和 stdio MCP 程序。以 `cclow --env /path/to/deployment/cclow.env` 启动，其中配置 MySQL DSN、管理员账号密码和主加密密钥。使用 HTTPS 反代时保留浏览器访问的 `Host`，并设置 `AGENT_SECURE_COOKIE=true`。

相对路径默认基于实际加载的环境文件所在目录。可通过 `AGENT_DEPLOY_ROOT` 指定基准目录，或分别设置 `AGENT_DATA_DIR`、`AGENT_CLI_ROOT`、`AGENT_WEB_ROOT`。默认路径依次是 `.local/data`、`.local/cli` 和 `web/dist`。完全由进程环境提供配置时，须用绝对路径设置基准目录，或分别提供三个绝对路径。启动会检查控制台入口和数据目录写权限，迁移命令可独立运行。

迁移已有服务时，从同一备份点恢复 MySQL 和持久数据目录，保留原 `AGENT_MASTER_KEY`，并准备历史配置仍引用的 CLI 版本。工作区、附件、产物、Skill 快照和本地执行记录随数据目录迁移。stdio MCP 按目标主机可执行文件路径配置。确认文件和凭证可访问后再启用业务流量。 [备份和恢复设计](docs/design.md#11-部署容量和运维)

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

CLI 程序位于 `AGENT_CLI_ROOT/<软件>/<版本>/bin/<程序>`，本机默认根目录为 `.local/cli`。从 Docker 镜像读取内置程序，二进制部署时由部署人员准备。登记时检查实际程序报告的版本，默认参数 `--version`。配套 Skill 可在公共 Skill 页上传或从 GitHub 导入，也可以从 `AGENT_CLI_ROOT/skills/<目录标识>/SKILL.md` 加载，目录中可附带参考文件。发布后从 CLI 资源关联。Agent 只需选择 CLI，并为这项绑定指定执行身份。

`agent-browser` 使用官方 CLI。登记入口为 `agent-browser/<版本>/bin/agent-browser`，账号模式选「不需要账号」。用官方 `agent-browser install` 准备 Chrome for Testing，再用 `AGENT_BROWSER_EXECUTABLE_PATH` 指定其可执行文件，或在该 CLI 的版本目录放名为 `chrome` 的可执行文件链接。通过 `AGENT_BROWSER_ALLOWED_DOMAINS` 配置可访问域名，逗号分隔，默认 `example.com,example.org`。将它设为 `*` 可打开任意 HTTP 或 HTTPS 域名。每个租户会话单独使用一个浏览器会话，修改域名配置后会切换到采用新配置的浏览器会话。截图可以通过现有文件工具发布。 [官方安装说明](https://agent-browser.dev/installation)

绑定平台公共 `lark-cli` 或 `gh` 并选择「个人账号」后，首次使用会在飞书收到授权链接。私聊直接回复原消息，群聊则私发给请求人。完成授权后可重新发送原请求。飞书沿用机器人应用的凭证，核对授权账号与消息发起人。默认请求文档创建、文档读取和离线续期权限，可以用 `AGENT_FEISHU_CLI_SCOPES` 配置业务需要的用户权限。GitHub 使用 GitHub App 的设备授权，启用 Device Flow 后，把公开的 Client ID 设置为 `AGENT_GITHUB_CLI_CLIENT_ID`。

个人账号按项目、入口、用户和 CLI 归属。cclow 通过供应商的 OAuth 接口获取和刷新凭证，加密保存到 MySQL。执行官方 CLI 时通过环境变量传入短期访问令牌。切换部署节点时，需要同一个 MySQL 和凭证加密主密钥。曾使用本机 Profile 的个人账号需要重新授权。

受管 CLI 驱动也可以返回一次性的标准输入凭证，供支持从 stdin 读取凭证的 CLI 使用。多个 CLI 驱动实现 `ScopedPersonalCLIDriver` 且注册同一个授权提供方时，可以在同一项目、入口和外部用户身份下共用一份授权。驱动在每次调用前检查可信运行来源。

## 接入与验证

在公共 Skill 或项目 Skill 的编辑页，可以上传 `SKILL.md` 或 ZIP，也可以从 GitHub 导入。输入公开仓库的 `owner/repo`，或粘贴 GitHub 的仓库、Skill 目录或 `SKILL.md` 文件链接。仅填写仓库时使用默认分支。引用可填分支、标签或提交 SHA，带斜杠的分支请在引用栏填写完整分支名，必要时用 `refs/heads/` 或 `refs/tags/` 指定类型。仓库包含多个 Skill 时填写目标目录。

选择「从 GitHub 导入并预览」后会显示固定提交及正文，保存才发布新修订。平台 CLI 配套 Skill 也可从 GitHub 导入，保留「CLI 配套 Skill」勾选后保存并关联 CLI。参考文件随正文保存为本地快照，分支或标签移动后仍可读到旧版本。下载归档上限为 32 MiB 和 4,096 个条目，所选 Skill 上限为 256 个条目和解压后 16 MiB。

Skill 文件较长时，读取工具会返回下一页的字节偏移量。使用相同文件路径和返回的 `offset` 即可继续读取。部署目录预装的 CLI Skill 每包最多 4,096 个文件、32 MiB，主文件最多 256 KiB。

- [三条代码导读](docs/walkthrough.md)
- [设计稿](docs/design.md)
- [HTTP、SSE 接入示例](docs/integration.md)
- [运行中的 OpenAPI](http://127.0.0.1:18080/openapi.json)
- 在本地运行 `./scripts/test.sh` 执行 Go 测试（含真实 MySQL 与竞态检测）、Go 静态检查以及前端测试和构建。默认使用本机独立的 `agentcore_test` 数据库。覆盖 `AGENT_MYSQL_TEST_DSN` 时使用库名以 `_test` 结尾的独立测试库。测试检查已配置的业务 DSN，拒绝使用业务库同名的测试库。
