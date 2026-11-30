# 后台配置助手实现计划

> 使用 superpowers:test-driven-development 分批实现。各批次分别验证接口、权限和正常入口。

**目标**　在 cclow 的 B 端通过对话选择公共模型、导入 Skill、安装公共 CLI 并配置项目 Agent。

**架构**　Go Core 新增 `internal/adminassistant`。B 端通过 `POST /admin/v1/assistant/turns` 提交所选 `model_id` 和当前会话可见消息，收到 SSE 执行进度和回复。助手将工具调用交给现有 control 层。安装和导入使用现有持久管理任务，HTTP 对话可追踪其进度。公共安装接口和公共能力页复用同一个入口。

**技术栈**　Go、Hertz、现有模型客户端和 MySQL 管理任务、React、TypeScript。

## 接口和约束

- 请求为 `{model_id,messages:[{role,content}]}`，公共模型在每轮开始时解析。客户端只提交 user 和 assistant 文本，最新一条必须是 user。
- SSE 事件为 `assistant.ready`、`assistant.text`、`assistant.activity`、`assistant.done`、`assistant.error`。文本传 `id,text`，活动传 `id,name,status,message,job_id?,url?`，状态为 `running`、`succeeded` 或 `failed`。`assistant.text` 每次只提交一条完整的可见 Agent 消息。
- 管理工具按动作登记并校验参数。项目、Agent、Skill、CLI 绑定通过控制面读取和 CAS 更新。账号授权链接只在管理事件里显示，Secret 由服务端解析。
- 公共 CLI 安装平台操作为 `POST /admin/v1/cli-installations`，请求 `{id,version?}`，返回持久化 ManagementJob。首个内置安装项为官方 `lark-cli`。现有版本目录可供项目继续引用。

## 实施批次

- [x] 用测试覆盖公共 CLI 安装任务的权限、幂等、发布和已有软件复用。实现 `Manager.CreateSharedCLIInstallation` 和 `cli_install_shared` worker。
- [x] 用测试覆盖 B 端助手的模型选择、管理工具进度、角色校验及 C 端凭证隔离。实现 `internal/adminassistant` 和 B 端 SSE。
- [x] 用前端测试覆盖模型切换、活动顺序和公共安装入口。接入后台导航、配置助手对话及公共能力页。
- [x] 更新管理契约，验证 Go 全套测试、前端测试和构建。在现有预览用模型和管理任务验证实际链路。

## 验证重点

- 管理请求使用当前管理员的身份，应用凭证无法提交助手轮次。
- 项目和公共资源的 ID 相同时，助手解析公共模型。
- 安装、扫描失败可在对话查看，已装的 CLI 能直接引用。
- 同一轮助手调用始终使用开始时选择的模型，后续轮次可切换。
- 撤销或变更后的配置继续经过现有管理层的校验和版本规则。
