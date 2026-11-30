# local 与 Docker 执行环境

部署时选择允许的驱动集合，项目再配置环境，Agent/CLI/进程工具引用环境。同一项目可以同时有 local、Docker 环境；驱动切换影响新任务，旧任务使用其冻结配置。

## 无 Docker 的部署

复制 `config.local-execution.example.json` 后填写已有 MySQL、模型和访问 Key 的环境变量。服务主机需要 Go 构建的 cclow 程序；运行 shell 使用 `/bin/sh`，CLI、Python 和依赖按实际业务在主机上预先安装。内置文件工具无需 Python。

```json
{"environment":{"data_root":"./data","enabled_drivers":["local"]}}
```

仅使用 local 时不需要 Docker Socket、Docker CLI 或镜像，也不会在启动时探测 Docker。若允许混用，配置 `"enabled_drivers":["local","docker"]`，并为 Docker 环境准备已有的执行镜像和 Socket。

部署开关不能通过租户 API 改动。省略开关仅启用 Docker；旧环境、旧 Run 省略 driver 时继续解释为 Docker。驱动不可用会报错，不会自动回退。

## 项目配置

创建项目的执行环境：

```json
{"id":"host","driver":"local","timeout_seconds":120}
```

Agent 设置 `"environment_id":"host"`。CLI binding 的 `environment_id` 必须与 Agent 的环境匹配。JSON 进程工具的 `environment_id` 选择其环境，`command` 使用主机绝对路径；例如 `"command":["/usr/local/bin/your-cli","query"]`，请按实际安装位置替换。

当前标准 API 继续使用 `/v1/config/environments`、`/v1/config/agents`、`/v1/config/cli-bindings` 和 `/v1/config/process-tools`，保持既有鉴权、幂等和版本检查规则。环境 `checks` 仍返回异步 Operation，local 检查结果包含 `driver: local`、`isolated_execution: false` 与实际支持的限制，不会执行业务 CLI。

local 环境只填写 driver、timeout 和必要的 `cli_env_refs`。容器专用的 image、network、uid/gid、memory_mib、cpu_millis、pids 和 cli_mounts 不适用，非空配置会被拒绝。CLI binding 的 mounts 同样不可用于 local；使用该 CLI 的配置参数或项目 HOME 目录。

工作文件位于 `data_root/workspaces/<项目哈希>/<会话哈希>/`；项目 HOME 为 `data_root/cli/<项目哈希>/home/`，XDG 配置和缓存位于该 HOME 下；调用标记及有界日志位于 `data_root/tasks/<项目哈希>/<执行ID哈希>/`。目录由服务生成，API 不接受宿主任意工作区路径。不要删除未核对调用的启动标记。

服务启动时确定 PATH；CLI 凭证通过显式 `cli_env_refs` 引用。HOME、PATH、XDG_*、CCLOW_* 不能由凭证映射覆盖。不同 CLI 是否支持 HOME/XDG、如何刷新登录状态，按其文档配置。框架不会自动完成 CLI 登录。

## stdio MCP

```json
{
  "id":"local-tools",
  "transport":"stdio",
  "command":["/absolute/path/to/mcp-server"],
  "timeout_seconds":30,
  "execution":{"driver":"local","timeout_seconds":120}
}
```

路径需要替换为主机实际程序。同项目、同会话、同服务配置版本复用连接进程；关闭连接或服务正常停机会取消进程。这里 `timeout_seconds` 是工具调用时限，不是 MCP 连接的闲置过期时间。远程 HTTP MCP 的行为不变。

## 能力与边界

- local 支持生成和运行脚本、内置文件工具、JSON 进程工具、stdio MCP、输入文件及产物。
- 支持运行超时、取消、输出截断和服务并发上限；单个文件或日志保存至多 20 MiB，聊天可见 stdout/stderr 各至多 16 KiB，超过部分使用产物引用。过大的真实输出只保存有界前缀，不能称为无限制完整日志。
- 内置文件工具拒绝路径穿越、符号链接和特殊文件，上传输入不能由内置写工具改写，发布产物保留不可变快照。
- local 不提供操作系统级项目隔离，也不限制 CPU、内存、网络或全部后代进程。任意脚本拥有服务账号的权限，可能接触其他项目文件或服务秘密；环境变量过滤不是安全隔离。输入文件的只读约定也不能阻止同账号脚本修改副本。
- CLI/脚本在当前服务内管理，正常取消针对持有的进程组；自行脱离进程组的程序不在强制终止保证内。
- 服务异常退出后不承诺进程继续运行、仍有超时控制或自动清理孤儿进程。存在已保存的完成结果时读取结果，否则标记 EXECUTION_UNKNOWN 并暂停，不自动重跑业务命令，不按旧 PID 杀进程。业务侧查询与幂等由 CLI 实现。
- 本地调用标记和结果默认保留，避免删除后误重放；文件和 MySQL 应一起备份。需要跨服务重启继续可核对执行时选择 Docker。

local 首版支持 Linux、macOS。升级代码不会自动给现有部署启用 local；请由管理员明确配置，当前生产实例不会因示例或演示操作改变。
