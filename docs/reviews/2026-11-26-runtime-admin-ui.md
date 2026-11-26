# 管理后台重构 UI 验收

隔离 MySQL 测试数据库 + 真实 Hertz Core + 独立 Web session/proxy + 正式 Vite 构建。模型提供者使用确定性测试 fixture，未花费用户供应商额度、未联系飞书真实机器人，未切换用户当前数据库。

已在浏览器完成：管理员登录、跨项目列表、新建项目、选择平台公共模型创建 Agent、使用新 Agent 配置飞书接入并加密保存测试凭证、在没有普通 API Binding 的新项目中提交调试、通过 SSE 收到回答、查看真实模型调用、刷新恢复原会话。测试凭证只有 fixture 值。

桌面视口 1440×960；手机 390×844；手机页面 document clientWidth 与 body scrollWidth 都为 390，无整体横向溢出。桌面左右显示对话与运行检查器，手机按顺序排列。浏览器开发日志无脚本错误/警告。页面测试同时验证明确模型 scope、本地环境的字段、Cookie/CSRF API、版本检查、密钥部分保存恢复以及停止真实调试请求。

![独立验收环境中的调试工作台](images/2026-11-26-admin-workbench.png)
