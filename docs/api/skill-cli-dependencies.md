# Skill、CLI 依赖与服务端软件目录

Skill 提供操作方法，CLI 提供实际命令。项目导入 Skill 后，Agent 选择该 Skill，平台根据依赖声明找到当前执行环境里的 CLI，并沿用已有 CLI 绑定的账号方式。仅安装命令不会自动生成 Skill；仅导入说明也不等于命令已安装。

## 推荐操作流程

1. 在项目的执行环境中选择 local 或 Docker。打开后台「CLI」，查看软件根目录和当前节点。
2. 在「公共能力」的「公共 CLI 软件」安装飞书 CLI，或由管理员在服务器安装工具。local 使用平台的 `tools/packages` 保存公共软件版本，`tools/bin` 提供默认入口。已有绝对路径也可以在后台登记绑定。
3. 点击「检查软件」，等待管理任务完成，查看可执行状态和版本。平台启动后、每 60 秒也会检查一次。GET 页面只读缓存，不会触发命令。
4. 上传含 `SKILL.md` 的包，或从 GitHub 导入。包里可以包含下文的 `cclow.yaml`。第三方包没有声明时，点击 Skill 的「CLI 依赖」补充。
5. 在 Agent 中选择 Skill。依赖自动装配；若需要 CLI 账号，在 CLI 绑定的「配置与授权」里配置，账号继续在「账号授权」连接。
6. 新建任务验证。未安装、版本不符、同名歧义等会在模型调用前失败，错误包含具体 CLI 名称与错误码。

软件安装、Skill 说明、账号授权是三个独立状态。检测使用临时 HOME，不会继承服务器登录用户的 CLI 会话，也不会证明业务账号已登录。聊天执行使用项目或用户绑定的授权，不读取管理员的个人 HOME。

## 标准 Skill 包

```text
feishu-docs/
├── SKILL.md
├── cclow.yaml
└── references/
    └── document-operations.md
```

`SKILL.md` 沿用通用 Skill 格式，写清使用场景、命令方法和输入输出。可选的 `cclow.yaml`：

```yaml
schema_version: 1
requires:
  cli:
    - name: lark-cli
      version: ">=1.0.0 <2.0.0"
    - name: jq
```

这里只是格式示例，实际命令名与版本范围应按你安装的 CLI 填写。不要把安装脚本、密钥、账号信息写入声明。

- `name` 为 CLI 逻辑名，1–96 个字母、数字、下划线或连字符，首字符为字母或数字。
- `version` 可省略；填写时使用 SemVer 范围，支持 `^1.2.0`、`>=1.0.0 <2.0.0` 等。
- 单包最多 32 个不重名依赖，声明不超过 64 KiB。仅允许一份 YAML 文档，不允许未知字段、锚点或别名。
- 没有声明的现有 Skill 保持兼容；导入不会执行里面的脚本。
- 平台补充的 `cli_requirements` 与包内声明同时生效。它不会改动原始包和内容版本；更新导入包时保留补充声明，历史恢复则恢复该历史修订的补充声明。

## local 软件目录

部署可选设置 `environment.cli_root`；执行环境可单独设置 `cli_root`。都不设置时 local 使用绝对路径 `<data_root>/tools`。平台启动会创建默认目录：

```text
tools/
├── bin/                       # 可发现的命令入口
│   └── my-cli -> ../packages/my-cli-1.2.3/bin/my-cli
└── packages/
    └── my-cli-1.2.3/           # 程序及依赖
```

手动安装时把完整程序及依赖安装在 `packages` 下；链接只允许指向软件根目录内部。升级推荐安装到新版本目录后再切换 `bin` 的链接。Node/Python 等基础运行时仍需由服务器提供。

已有系统软件不必挪动，可在后台「绑定已有 CLI」填写绝对 argv 路径，例如：

```json
{
  "id": "feishu-tools",
  "environment_id": "analysis-local",
  "provides": ["lark-cli"],
  "command": ["/absolute/path/to/lark-cli"],
  "version_args": ["--version"]
}
```

`command` 是参数数组，不是 shell 字符串；推荐绝对路径，已有 PATH 命令也会在实际执行环境中解析并固定为绝对路径；`version_args` 默认 `--version`，会追加在 `command` 后。版本子命令不同的工具可填 `["version"]`。命令存在但不支持版本参数时为 `version_unknown`；没有版本要求仍可使用，有范围要求则必须可报告版本。检测仅返回解析后的版本，不公开原始输出。

软件目录属于节点上的运行设施，可以供多个项目复用。工作区和账号仍遵循项目/用户自己的配置；local 文件夹模式没有操作系统级租户隔离。

## Docker 软件目录

`cli_root` 指所选镜像内部的绝对路径。软件应预装在该环境的 digest 固定镜像中，或使用平台已有托管 CLI 安装与只读挂载；在宿主机 `tools/bin` 放文件不会使 Docker 内自动可用。

检查实际在同一个镜像中执行，使用配置的 UID/GID，只读软件挂载、临时 HOME、禁用网络，不挂账号 Profile 或工作区。检查需要镜像提供 Python 3；已有执行环境本来也使用 Python 运行辅助程序。缺少运行时或容器不可用时显示 `check_failed`。

## 自动选择规则

对每个已启用 Skill 的 CLI 依赖：

1. 优先使用 Agent 显式选择且能提供该逻辑名的唯一绑定。
2. 否则使用同项目、同执行环境中能提供该名的唯一绑定。`provides` 省略时使用绑定 ID。
3. 同一优先级多个匹配返回 `CLI_DEPENDENCY_AMBIGUOUS`，不猜选账号。
4. 没有绑定时使用该环境 `cli_root/bin/<name>`；这种方式不自动附加任何账号。

不同 Skill 对同一 CLI 的版本范围都需要满足。Agent 可以额外显式选择没有 Skill 声明的 CLI。依赖面板是环境级预览，不含某个 Agent 的显式选择；最终任务按 Agent 配置解析。

## 管理接口

全部仅管理员可用，C 端协议保持独立。完整定义见 [管理接口协议](admin.md)。

| 方法与路径（项目路径前缀为 `/admin/v1/tenants/{tenant_id}`） | 行为 |
| --- | --- |
| `GET /environments/{resource_id}/cli-tools` | 当前节点缓存：`node_id/environment_id/driver/cli_root/status/checked_at/items`；`unchecked` 表示尚无该配置的检查结果 |
| `POST /environments/{resource_id}/cli-checks` | JSON `{}`，带 `Idempotency-Key`；202 返回 ManagementJob 与 Location；同一键重放同任务 |
| `GET /skills/{resource_id}/dependencies?environment_id=...` | 合并依赖列表与环境缓存；不传环境返回 `environment_required`，不执行命令 |
| `PATCH /skills/{resource_id}` | 用 `cli_requirements` 编辑项目补充声明；带当前 `If-Match` 和 `Idempotency-Key` |

检查任务沿用 `management-jobs/{id}` 轮询、取消和历史，不添加 C 端软件管理权限。账号授权沿用现有 CLI provider/connection 接口。

清单顶层状态为 `unchecked/checked/check_failed`；单项可能为 `available/version_unknown/not_installed/not_executable/invalid_path/changed/check_failed`。检查失败保留错误码并清空旧清单，避免误显示旧版本仍可用。`authorization_configured` 只说明已配授权方式，不表示账号当前有效。

常用错误：`CLI_DEPENDENCY_MISSING`、`CLI_DEPENDENCY_AMBIGUOUS`、`CLI_VERSION_UNKNOWN`、`CLI_VERSION_MISMATCH`、`CLI_NOT_EXECUTABLE`、`CLI_PATH_ESCAPE`、`CLI_CHECK_REQUIRED`、`CLI_SOFTWARE_CHANGED`、`CLI_PROBE_FAILED`。

## 边界与升级

- 每个版本命令超时 5 秒，最多四并发；单次管理检查总时限 45 秒。只扫描 `bin`，最多 128 个目录项和 128 个显式绑定。
- 缓存为节点内存状态，重启后重新检查；接口包含节点 ID。多节点部署需要每个执行节点准备软件，这一版不提供节点调度或软件分发。
- local 的 Run 固定实际可执行路径与元数据指纹，包含设备、inode 和变更时间，能识别保留 mtime 的替换。运行中发现可执行文件被替换，停止当前任务并提示重新提交，不悄悄沿用新的入口链接。
- Docker 使用实际镜像的检查结果和固定镜像 digest；执行前仍在容器内批量核验可执行文件身份，版本结果可以缓存，不用缓存代替软件身份检查。软件或配置更新后重新检查并提交新任务。
- 指纹用于发现可执行文件变更，不是整个 npm/Python 依赖树的不可变快照。请用新版本目录加入口切换升级；不要原地修改运行中的依赖树。

## 公共能力和调试

在项目中导入 Skill 后点击「发布到公共库」。其他项目从公共库选择具体修订，可在公共库更新后单独升级。项目引用指向已有的内容快照，运行任务按提交时所选版本读取文件。

在「公共能力」中查看共享软件目录。管理员可把不同版本的软件安装到 `tools/packages`，在 `tools/bin` 中用链接指向当前版本。项目从 Skill 的依赖页选择公共软件时，绑定保存真实执行路径与精确版本约束。升级时安装到新目录，再编辑项目绑定。账号连接、工作文件和临时目录分别按项目或会话管理。

新项目自动使用 local（部署需要启用 local）。会话的工作目录为 `workspaces/<项目哈希>/<会话哈希>`，默认 HOME、临时目录及 XDG 缓存位于对应的 `sessions` 子目录。需要文件式 CLI 账号时，HOME 指向所选账号目录，XDG 缓存和临时目录仍按会话区分。每个会话由现有任务队列串行执行。local 用于受信任的代码，目录划分不会限制进程访问同一系统账号下的其他路径。

Responses 模型在配置中可设置推理强度、开启调试摘要。调试工作台流式展示可用摘要，完成后可从模型调用记录查看。同时显示工具结果状态、实际读取的 Skill 名称和 Token 用量。摘要依赖上游模型及账号能力。
