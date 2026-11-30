---
name: reports
description: 汇总 CLI 查询结果，核对来源并生成可下载的 CSV 或文本报告。
---

先确认报告目标、时间范围和筛选条件。通过已经安装的业务 CLI 的帮助或 Schema 查询确定命令，不猜测内部 API。

执行 CLI 后检查退出码和结构化输出；需要加工时，自行生成 Python 脚本并通过执行工具运行。遇到错误先检查输入和输出，修正后再执行。业务身份、权限和审批由 CLI 决定。

阅读 `references/report-format.md` 了解输出规范。发布前读取结果文件并核对总数、字段和来源，再通过 publish_artifact 提交产物，回答中提供产物 ID 和必要的说明。
