/* Throwaway interaction prototype. All state is in memory. No API requests,
 * credentials, browser storage, real scheduling, or production writes. */
(() => {
  "use strict";
  const $ = (selector) => document.querySelector(selector);
  const esc = (v = "") =>
    String(v).replace(
      /[&<>"']/g,
      (c) =>
        ({
          "&": "&amp;",
          "<": "&lt;",
          ">": "&gt;",
          '"': "&quot;",
          "'": "&#39;",
        })[c],
    );
  const paths = {
    grid: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
    bot: "M8 4h8M12 4V2M5 7h14a2 2 0 0 1 2 2v10H3V9a2 2 0 0 1 2-2zM7 12h.01M17 12h.01M8 16h8",
    model: "M12 3l9 5v8l-9 5-9-5V8zM3 8l9 5 9-5M12 13v8",
    channel: "M12 3v6M5 21v-5h14v5M12 9v7M9 3h6M2 21h6M16 21h6",
    chat: "M21 11a8 8 0 0 1-8 8H7l-5 3V11a9 9 0 0 1 19 0z",
    book: "M3 4h6a4 4 0 0 1 3 2 4 4 0 0 1 3-2h6v15h-6a4 4 0 0 0-3 2 4 4 0 0 0-3-2H3zM12 6v15",
    settings: "M4 7h16M4 17h16M8 4v6M16 14v6",
    plus: "M12 5v14M5 12h14",
    check: "M5 12l4 4L19 6",
    close: "M6 6l12 12M18 6 6 18",
    arrow: "M14 5l-7 7 7 7",
    search: "M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM16 16l6 6",
    globe:
      "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0zM3 12h18M12 3a19 19 0 0 1 0 18 19 19 0 0 1 0-18z",
    key: "M8 14a5 5 0 1 1 0-10 5 5 0 0 1 0 10zM12 12l9 9M17 17l3-3",
    spark: "m12 3 2.6 6.4L21 12l-6.4 2.6L12 21l-2.6-6.4L3 12l6.4-2.6z",
    clock: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0zM12 7v5l3 2",
    copy: "M9 9h12v12H9zM15 5V3H3v12h2",
    terminal: "m4 6 5 5-5 5M12 17h8",
    link: "m9 15 6-6M8 17l-2 2a4 4 0 0 1-5-5l5-5a4 4 0 0 1 5 0M16 7l2-2a4 4 0 0 1 5 5l-5 5a4 4 0 0 1-5 0",
    info: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0zM12 11v6M12 7h.01",
    menu: "M4 6h16M4 12h16M4 18h16",
    send: "m3 3 19 9-19 9 4-9-4-9zM7 12h15",
    shield: "M12 2l9 4v6c0 5-9 10-9 10S3 17 3 12V6zM8 12l3 3 5-6",
    bolt: "m14 2-9 12h7l-2 8 9-12h-7z",
  };
  const icon = (name) =>
    `<svg aria-hidden="true" viewBox="0 0 24 24"><path d="${paths[name] || paths.grid}"/></svg>`;
  const btn = (text, action, classes = "", attrs = "") =>
    `<button type="button" class="btn ${classes}" data-action="${action}" ${attrs}>${text}</button>`;
  const tag = (text, tone = "") => `<span class="tag ${tone}">${text}</span>`;
  const field = (
    label,
    name,
    value = "",
    hint = "",
    type = "text",
    required = false,
    extra = "",
  ) =>
    `<label class="field"><span class="label">${label}${required ? ' <span class="muted">*</span>' : ""}</span><input name="${name}" type="${type}" value="${esc(value)}" ${required ? "required" : ""} ${extra}>${hint ? `<span class="hint">${hint}</span>` : ""}</label>`;
  const options = (items, selected) =>
    items
      .map(
        ([value, label]) =>
          `<option value="${esc(value)}" ${value === selected ? "selected" : ""}>${esc(label)}</option>`,
      )
      .join("");
  const models = [
    {
      id: "public-sol",
      scope: "platform",
      name: "GPT-6.1 Sol",
      provider: "OpenAI",
      model: "gpt-6.1-sol",
      endpoint: "https://api.openai.com/v1",
      ready: true,
      note: "通用问答、复杂推理与工具调用",
    },
    {
      id: "public-deepseek",
      scope: "platform",
      name: "DeepSeek Chat",
      provider: "DeepSeek",
      model: "deepseek-chat",
      endpoint: "https://api.deepseek.com",
      ready: false,
      note: "平台可选的另一种模型服务",
    },
    {
      id: "docs-private",
      scope: "docs",
      name: "项目私有模型",
      provider: "兼容服务",
      model: "internal-chat",
      endpoint: "https://model.example.com/v1",
      ready: true,
      note: "仅文档助手项目内可选择",
    },
  ];
  const initialAgents = () => [
    {
      id: "assistant",
      name: "文档问答",
      description: "检索知识资料，回答团队的问题。",
      model: "public-sol",
      prompt:
        "你是文档助手。根据检索到的资料回答问题，保留来源；资料不足时说明不确定性。",
      caps: ["knowledge", "files"],
      web: true,
      feishu: false,
    },
    {
      id: "reporter",
      name: "报告助手",
      description: "整理资料，生成可交付的报告文件。",
      model: "public-sol",
      prompt: "请整理用户提供的资料，按目标生成结构清楚的报告。",
      caps: ["reports", "files", "script"],
      web: false,
      feishu: false,
    },
  ];
  const projects = [
    {
      id: "docs",
      name: "文档助手",
      description: "面向团队的文档问答和资料整理。",
      agents: initialAgents(),
      color: "purple",
    },
    {
      id: "business",
      name: "业务助手",
      description: "通过业务 CLI 完成查询与日常操作。",
      agents: [
        {
          id: "business-agent",
          name: "业务助理",
          description: "查询业务数据，处理标准操作。",
          model: "public-sol",
          prompt: "业务操作通过配置的 CLI 执行。",
          caps: ["cli"],
          web: true,
          feishu: false,
        },
      ],
      color: "teal",
    },
  ];
  const capabilities = [
    {
      id: "knowledge",
      kind: "knowledge",
      name: "企业知识库",
      description: "连接公司维护的检索服务，回答时附上来源。",
      meta: "知识检索 · 企业检索服务",
      icon: "book",
    },
    {
      id: "files",
      kind: "execution",
      name: "工作区文件",
      description: "读取、编辑和生成当前会话的文件。",
      meta: "文件能力 · 会话独立工作区",
      icon: "book",
    },
    {
      id: "reports",
      kind: "skills",
      name: "报告撰写",
      description: "结构化整理资料、撰写和校对报告。",
      meta: "Skill · 按需加载",
      icon: "spark",
    },
    {
      id: "mcp",
      kind: "mcp",
      name: "公司工具服务",
      description: "通过 MCP 发现和使用外部工具。",
      meta: "MCP · HTTP 接入",
      icon: "link",
    },
    {
      id: "cli",
      kind: "execution",
      name: "飞书 CLI",
      description: "执行已配置并授权的飞书业务命令。",
      meta: "CLI · 隔离执行环境",
      icon: "terminal",
    },
    {
      id: "script",
      kind: "execution",
      name: "脚本执行",
      description: "让 Agent 生成并执行复杂任务所需的脚本。",
      meta: "脚本 · 隔离执行环境",
      icon: "terminal",
    },
  ];
  const sessions = [
    {
      project: "docs",
      id: "s1",
      title: "公司的报销流程是什么？",
      source: "网页",
      agent: "assistant",
      state: "已完成",
      count: 6,
    },
    {
      project: "docs",
      id: "s2",
      title: "整理本周的产品更新",
      source: "飞书私聊",
      agent: "reporter",
      state: "执行中",
      count: 3,
    },
  ];
  projects.forEach((p) => {
    p.capabilities = capabilities.map((c) => ({ ...c }));
  });
  const schedules = [];
  let current = "docs",
    page = "overview",
    modelTab = "all",
    libraryTab = "all",
    sessionTab = "conversations",
    modal = null,
    draft = null,
    wizard = null,
    mobile = false;
  let search = "",
    editorChat = [],
    toastTimer;
  const project = () => projects.find((p) => p.id === current) || projects[0];
  const projectCapabilities = () => project().capabilities;
  const model = (id) => models.find((m) => m.id === id);
  const available = () =>
    models.filter((m) => m.scope === "platform" || m.scope === current);
  const agentName = (id) =>
    project().agents.find((a) => a.id === id)?.name || "文档问答";
  const callback = () =>
    `${location.origin}/ingress/v1/feishu/${current}-feishu/events`;
  const navItems = [
    ["overview", "概览", "grid"],
    ["agents", "Agents", "bot"],
    ["channels", "接入渠道", "channel"],
    ["sessions", "会话与任务", "chat"],
    ["capabilities", "能力库", "book"],
    ["settings", "项目设置", "settings"],
  ];

  function notify(text) {
    $("#toast").textContent = text;
    $("#toast").classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => $("#toast").classList.remove("show"), 3500);
  }
  function heading(title, description, action = "", eyebrow = "") {
    return `<div class="page-heading"><div>${eyebrow ? `<p class="eyebrow">${eyebrow}</p>` : ""}<h1>${title}</h1><p class="desc">${description}</p></div><div class="actions">${action}</div></div>`;
  }
  function route(next) {
    page = next;
    mobile = false;
    search = "";
    modal = null;
    location.hash = next;
    render();
    window.scrollTo(0, 0);
  }
  function modelDisplay(m) {
    return m
      ? `${esc(m.name)} ${tag(m.scope === "platform" ? "平台提供" : "项目自建", m.scope === "platform" ? "purple" : "")}`
      : "未选择模型";
  }
  function shell() {
    const p = project(),
      globalPage = ["projects", "models"].includes(page);
    return `<div class="prototype-bar"><div><strong>交互原型 · 演示数据</strong><span class="bar-description">所有操作仅在当前页面模拟，不连接真实服务。请勿填写真实密钥。</span></div><div class="bar-actions"><button data-action="architecture">查看服务拆分</button><button data-action="reset">重新开始演示</button></div></div>
      <aside class="sidebar ${mobile ? "open" : ""}"><a class="brand" href="#projects" data-action="nav" data-page="projects"><span class="logo">c</span>cclow<small>CONSOLE</small></a>
      <nav class="nav" aria-label="平台导航">${[
        ["projects", "所有项目", "grid"],
        ["models", "模型服务", "model"],
      ]
        .map(
          ([id, label, i]) =>
            `<button data-action="nav" data-page="${id}" class="${page === id ? "active" : ""}">${icon(i)}${label}</button>`,
        )
        .join("")}</nav>
      <div class="sidebar-divider"></div><div class="sidebar-label">项目工作空间</div><div class="project-selector"><span class="project-avatar">${esc(p.name[0])}</span><select aria-label="切换项目" data-change="project">${options(
        projects.map((x) => [x.id, x.name]),
        current,
      )}</select></div>
      <nav class="nav" aria-label="项目导航">${navItems.map(([id, label, i]) => `<button data-action="nav" data-page="${id}" class="${page === id || (page === "editor" && id === "agents") || (page === "wizard" && id === "channels") ? "active" : ""}">${icon(i)}${label}</button>`).join("")}</nav>
      <div class="sidebar-bottom"><div class="callout neutral small">${icon("info")}<span>先配置 Agent，再接入网页、飞书或业务系统。</span></div><div class="identity"><span>管</span><div>平台管理入口<br><span class="muted small">当前展示演示配置</span></div></div></div></aside>
      <div class="shell"><header class="topbar"><div class="breadcrumbs"><button class="icon-btn mobile-menu" data-action="mobile" aria-label="打开菜单">${icon("menu")}</button><span>${globalPage ? "平台" : esc(p.name)}</span><span class="slash">/</span><strong>${globalPage ? (page === "projects" ? "所有项目" : "模型服务") : page === "editor" ? "Agent 配置" : page === "wizard" ? "接入飞书" : navItems.find((x) => x[0] === page)?.[1] || "概览"}</strong></div><div class="topbar-right"><span class="demo">交互预览</span><span>中文</span></div></header><main class="content fade-in" id="main">${content()}</main></div>`;
  }
  function content() {
    return (
      {
        projects: projectPage,
        overview: overviewPage,
        agents: agentsPage,
        editor: editorPage,
        channels: channelsPage,
        wizard: wizardPage,
        models: modelsPage,
        capabilities: capabilitiesPage,
        sessions: sessionsPage,
        settings: settingsPage,
      }[page] || overviewPage
    )();
  }
  function render() {
    $("#app").innerHTML = shell();
    $("#overlay").innerHTML = modal ? dialog() : "";
  }
  function projectPage() {
    return (
      heading(
        "所有项目",
        "每个项目拥有独立的 Agents、能力配置和会话。",
        btn(icon("plus") + "新建项目", "new-project", "primary"),
        "workspace",
      ) +
      `<div class="grid three">${projects.map((p) => `<article class="panel project-card"><div class="project-avatar">${esc(p.name[0])}</div><h2>${esc(p.name)}</h2><p class="desc">${esc(p.description)}</p><div class="project-meta"><span>${p.agents.length} 个 Agent</span><span>${p.agents.filter((a) => a.web || a.feishu).length} 个已接入</span></div>${btn("进入项目", "open-project", "wide", `data-id="${p.id}"`)}</article>`).join("")}<button class="add-card" data-action="new-project">${icon("plus")}<strong>创建下一个 AI 应用</strong><span>从一个项目和一个 Agent 开始</span></button></div><div class="callout neutral section-gap">${icon("model")}<span>平台模型统一维护，各项目按需选择。项目也可以添加自己的模型服务。</span></div>`
    );
  }
  function overviewPage() {
    const p = project(),
      connected = p.agents.some((a) => a.feishu);
    return (
      heading(
        esc(p.name),
        esc(p.description),
        btn(icon("plus") + "新建 Agent", "new-agent", "primary"),
        "project workspace",
      ) +
      `<section class="welcome-card"><div><h2>${connected ? "飞书接入流程已完成" : "让你的 Agent 在飞书里工作"}</h2><p class="desc">${connected ? "当前为原型中的演示状态，可以继续体验调试流程。" : "选择 Agent、填写飞书凭证、配置事件，跟着步骤完成接入。"}</p><div class="actions section-gap">${btn(connected ? "查看接入配置" : "接入飞书机器人", "start-feishu", "primary")}${btn("查看所有渠道", "nav", "ghost", 'data-page="channels"')}</div></div><span class="decor">${icon("channel")}</span></section>
    <div class="stats"><div class="stat"><div class="stat-label">${icon("bot")}Agents</div><strong>${p.agents.length}</strong><small>按用途配置</small></div><div class="stat"><div class="stat-label">${icon("model")}可选模型</div><strong>${available().length}</strong><small>平台＋项目</small></div><div class="stat"><div class="stat-label">${icon("channel")}已接入渠道</div><strong>${(p.agents.some((a) => a.web) ? 1 : 0) + (connected ? 1 : 0)}</strong><small>${connected ? "含飞书演示" : "网页对话"}</small></div></div>
    <div class="overview-grid"><section class="panel"><div class="panel-head"><h2>我的 Agents</h2>${btn("管理 Agents", "nav", "ghost small", 'data-page="agents"')}</div>${p.agents.map((a, i) => `<div class="agent-row"><div class="agent-icon ${i % 2 ? "teal" : ""}">${icon("bot")}</div><div class="info"><strong>${esc(a.name)}</strong><p>${esc(model(a.model)?.name || "待选择模型")} · ${a.caps.length} 项能力</p></div><div class="actions">${btn("试聊", "test-agent", "ghost small", `data-id="${a.id}"`)}${btn("配置", "edit-agent", "small", `data-id="${a.id}"`)}</div></div>`).join("")}</section>
    <section class="panel"><div class="panel-head"><h2>项目起步</h2>${tag("3 个步骤")}</div><div class="checklist"><div class="checkline"><span class="circle done">${icon("check")}</span><div><strong>准备一个可用的模型</strong><p>直接使用平台模型，也可自行添加。</p><a href="#models" data-action="nav" data-page="models">查看模型服务</a></div></div><div class="checkline"><span class="circle done">${icon("check")}</span><div><strong>配置你的 Agent</strong><p>选择模型、指令和可用能力。</p><a href="#agents" data-action="nav" data-page="agents">进入 Agent 配置</a></div></div><div class="checkline"><span class="circle ${connected ? "done" : ""}">${connected ? icon("check") : "3"}</span><div><strong>接入实际使用场景</strong><p>网页、飞书或 Webhook。</p><a href="#channels" data-action="nav" data-page="channels">${connected ? "查看接入渠道" : "完成飞书接入"}</a></div></div></div></section></div>
    <div class="callout neutral section-gap">${icon("shield")}<span>当前项目的数据与会话独立。平台公共模型可共享选择，项目自建模型只在当前项目可用。</span></div>`
    );
  }
  function agentsPage() {
    return (
      heading(
        "Agents",
        "每个 Agent 都有自己的职责、模型和可用能力。",
        btn(icon("plus") + "新建 Agent", "new-agent", "primary"),
      ) +
      `<div class="grid three">${project()
        .agents.map(
          (a, i) =>
            `<article class="panel agent-card"><div class="card-head"><div class="agent-icon ${i % 2 ? "teal" : ""}">${icon("bot")}</div><div><h2>${esc(a.name)}</h2><span class="muted small">${i === 0 ? "项目默认 Agent" : "专用 Agent"}</span></div>${tag(a.web || a.feishu ? "已接入" : "待接入", a.web || a.feishu ? "green" : "amber")}</div><p class="description">${esc(a.description)}</p><div class="model-chip">${icon("model")}${esc(model(a.model)?.name || "待选择模型")}${tag(model(a.model)?.scope === "platform" ? "平台提供" : "项目自建")}</div><div class="card-tags">${a.caps.map((c) => tag(esc(projectCapabilities().find((x) => x.id === c)?.name || c))).join("")}</div><div class="card-actions">${btn("配置 Agent", "edit-agent", "primary", `data-id="${a.id}"`)}${btn("试聊", "test-agent", "", `data-id="${a.id}"`)}${btn("接入", "connect-agent", "ghost", `data-id="${a.id}"`)}</div></article>`,
        )
        .join(
          "",
        )}<button class="add-card" data-action="new-agent">${icon("plus")}<strong>添加一种新的工作方式</strong><span>例如问答、报告或业务操作</span></button></div>`
    );
  }
  function editorPage() {
    if (!draft) return agentsPage();
    const m = model(draft.model);
    return (
      `<button class="back" data-action="nav" data-page="agents">${icon("arrow")}返回 Agents</button>` +
      heading(
        esc(draft.name || "新 Agent"),
        "围绕职责配置，在右侧直接试聊。",
        btn("接入到渠道", "connect-draft", ""),
        "agent configuration",
      ) +
      `<div class="editor-grid"><form class="panel" id="agent-form" data-form="agent"><section class="editor-section"><h2>基本信息</h2><div class="fields">${field("Agent 名称", "name", draft.name, "用一个容易辨认的名称描述它的用途。", "text", true)}${field("一句话介绍", "description", draft.description)}<label class="field"><span class="label">它应该怎样工作？</span><textarea name="prompt" rows="6" placeholder="告诉 Agent 它的职责、回答风格和需要遵守的约定。">${esc(draft.prompt)}</textarea><span class="hint">系统指令会用于这个 Agent 的每次新任务。</span></label></div></section>
    <section class="editor-section"><div class="section-title"><h2>使用的模型</h2>${btn("更换模型", "pick-model", "ghost small")}</div><div class="selected-model"><span class="provider">${m?.provider === "OpenAI" ? "O" : "M"}</span><div class="model-info"><strong>${esc(m?.name || "未选择")}</strong><p>${esc(m?.provider || "")} · ${esc(m?.model || "")}</p></div>${tag(m?.scope === "platform" ? "平台提供" : "项目自建", "purple")}</div><p class="section-note">平台模型统一维护凭证；项目自建模型由当前项目管理。</p></section>
    <section class="editor-section"><div class="section-title"><h2>它可以使用哪些能力？</h2><a href="#capabilities" data-action="nav" data-page="capabilities" class="small">管理能力库</a></div>${projectCapabilities()
      .map(
        (c) =>
          `<label class="capability-option"><input type="checkbox" name="caps" value="${c.id}" ${draft.caps.includes(c.id) ? "checked" : ""}><div><strong>${esc(c.name)}</strong><p>${esc(c.description)}</p></div></label>`,
      )
      .join(
        "",
      )}<div class="callout neutral section-gap">${icon("terminal")}<span>CLI 和脚本使用隔离执行环境。环境与命令配置在能力库中维护。</span></div></section>
    <section class="editor-section"><details><summary>高级配置：上下文、任务预算与内部标识</summary><div class="fields two">${field("上下文压缩触发比例", "compression", "0.8", "接近上下文预算时自动整理历史。", "number", false, 'min="0.1" max="0.95" step="0.05"')}${field("单个任务最长时间（秒）", "timeout", "600", "", "number", false, 'min="10"')}${field("内部标识", "internalId", draft.id, "系统自动生成，已有 Agent 保持原标识。", "text", false, "disabled")}</div></details></section>
    <footer class="editor-footer"><span>仅保存到本次原型演示</span><div class="actions">${btn("取消", "nav", "", 'data-page="agents"')}<button class="btn primary" type="submit">保存配置</button></div></footer></form>
    <aside class="panel debug-panel"><div class="debug-header">${icon("chat")}调试对话 ${tag("演示")}</div><div class="debug-model">当前模型：${esc(m?.name || "未选择")} · ${m?.scope === "platform" ? "平台提供" : "项目自建"}</div><div class="debug-area">${editorChat.length ? editorChat.map((c) => `<div class="bubble ${c.role === "user" ? "user" : ""}">${c.role === "assistant" ? "<small>演示回复 · 未调用模型</small>" : ""}${esc(c.text)}</div>`).join("") : `<div class="debug-empty">${icon("chat")}<p>在这里试聊你的 Agent<br>调整配置时随时验证思路</p></div>`}</div><form class="debug-compose" data-form="debug"><input aria-label="调试消息" name="text" placeholder="问一个测试问题…" required autocomplete="off"><button class="btn primary" aria-label="发送调试消息">${icon("send")}</button></form></aside></div>`
    );
  }
  function channelsPage() {
    const p = project(),
      a = p.agents.find((x) => x.web) || p.agents[0],
      f = p.agents.find((x) => x.feishu);
    return (
      heading(
        "接入渠道",
        "把 Agent 接到用户实际使用的地方。每个渠道都明确绑定一个 Agent。",
      ) +
      `<div class="channel-list"><section class="panel channel-row"><div class="channel-logo">${icon("globe")}</div><div class="channel-info"><h2>网页对话 ${tag(a?.web ? "已配置" : "待配置", a?.web ? "green" : "amber")}</h2><p>让用户通过网页与 Agent 对话。</p><div class="connected-line">当前 Agent：${esc(a?.name || "待选择")}</div></div><div class="actions">${btn("配置", "web-config")}${btn("打开对话", "test-agent", "primary", `data-id="${a?.id || ""}"`)}</div></section><section class="panel channel-row"><div class="channel-logo feishu">${icon("channel")}</div><div class="channel-info"><h2>飞书机器人 ${tag(f ? "流程已完成" : "待接入", f ? "green" : "amber")}</h2><p>接收私聊、群聊与话题消息，任务结束后回复。</p><div class="connected-line">${f ? `当前 Agent：${esc(f.name)} · 演示配置` : "跟随接入引导填写凭证，自动生成回调地址。"}</div></div><div class="actions">${btn(f ? "重新体验接入" : "开始接入", "start-feishu", "primary")}</div></section><section class="panel channel-row"><div class="channel-logo webhook">${icon("link")}</div><div class="channel-info"><h2>Webhook ${tag("待接入", "amber")}</h2><p>让业务系统通过标准事件触发 Agent。</p><div class="connected-line">按业务传入的会话标识连续处理任务。</div></div><div class="actions">${btn("配置 Webhook", "webhook-config")}</div></section></div><div class="callout neutral section-gap">${icon("info")}<span>接入渠道与工具能力分别配置：飞书机器人负责收发消息，飞书 CLI 负责执行业务命令。</span></div>`
    );
  }
  function wizardPage() {
    if (!wizard) return channelsPage();
    const w = wizard,
      selected =
        project().agents.find((a) => a.id === w.agent) || project().agents[0];
    const labels = [
      ["选择 Agent", "确定谁来回答"],
      ["连接飞书", "填写应用凭证"],
      ["配置事件", "复制地址并发布"],
      ["开始使用", "确认接入流程"],
    ];
    let body = "";
    if (w.step === 0)
      body = `<h2>谁来回答飞书中的问题？</h2><p class="wizard-intro">选择当前项目里的一个 Agent，模型和能力会直接复用。</p>${project()
        .agents.map(
          (a) =>
            `<label class="choice ${w.agent === a.id ? "selected" : ""}"><input type="radio" name="feishuAgent" value="${a.id}" data-change="wizard-agent" ${w.agent === a.id ? "checked" : ""}><span class="agent-icon">${icon("bot")}</span><span class="choice-content"><strong>${esc(a.name)}</strong><p>${esc(model(a.model)?.name)} · ${esc(a.description)}</p></span></label>`,
        )
        .join(
          "",
        )}<div class="callout neutral section-gap">${icon("info")}<span>私聊、群聊和群内话题各自保存上下文，持续消息会进入对应会话。</span></div>`;
    if (w.step === 1)
      body = `<h2>连接你的飞书应用</h2><p class="wizard-intro">先在飞书创建企业自建应用并启用机器人，再把凭证填在这里。</p><div class="callout space-bottom">${icon("info")}<span>当前是交互原型，请使用演示值，连接检查也会模拟执行。${btn("填入演示凭证", "fill-demo", "ghost small")}</span></div><form id="feishu-form" class="fields two">${field("App ID", "appId", w.appId, "凭证与基础信息 → App ID", "text", true, 'placeholder="cli_…"')}${field("App Secret", "appSecret", w.appSecret, "凭证与基础信息 → App Secret", "password", true, 'autocomplete="new-password"')}${field("Verification Token", "token", w.token, "事件与回调 → 加密策略", "password", true, 'autocomplete="new-password"')}${field("Encrypt Key（可选）", "encrypt", w.encrypt, "启用事件加密时填写。", "password", false, 'autocomplete="new-password"')}</form><p class="section-note">正式版本将在此页保存凭证，无需单独创建密钥或填写引用 ID。</p><div class="actions section-gap">${btn(w.checked ? icon("check") + "演示检查已通过" : "模拟连接检查", "check-feishu", w.checked ? "" : "primary")}${w.checked ? tag("应用身份与机器人信息可用（模拟）", "green") : ""}</div>`;
    if (w.step === 2)
      body = `<h2>让飞书把消息发到这里</h2><p class="wizard-intro">在飞书的“事件与回调”中使用 HTTP 回调。按下面三步完成。</p><div class="steps-list"><div class="instruction"><span class="number">1</span><div><strong>保存事件请求地址</strong><p>选择将事件发送至开发者服务器，粘贴这个地址。</p></div></div><div class="code-box"><code>${esc(callback())}</code>${btn(icon("copy") + "复制", "copy-callback", "small")}</div><div class="instruction"><span class="number">2</span><div><strong>添加事件与消息权限</strong><p>订阅 <code>im.message.receive_v1</code>。开启读取机器人私聊消息和以机器人身份发消息；群聊测试再开启接收 @ 消息。</p></div></div><div class="instruction"><span class="number">3</span><div><strong>发布应用，把自己加入可用范围</strong><p>完成企业所需的审核，在飞书里找到机器人。</p></div></div></div><label class="check-box"><input type="checkbox" data-change="published" ${w.published ? "checked" : ""}>我已完成上述配置（原型演示，可勾选继续）</label><div class="callout neutral section-gap">${icon("info")}<span>当前地址仅演示正式配置的样式；原型不会注册渠道或向飞书发送消息。</span></div>`;
    if (w.step === 3)
      body = `<div class="success-view"><span class="success-emblem">${icon("check")}</span><h2>飞书接入流程预览完成</h2><p class="wizard-intro">正式接入后，在飞书给机器人发一条“你好”即可开始。</p><div class="summary-list"><div><span>项目</span><strong>${esc(project().name)}</strong></div><div><span>Agent</span><strong>${esc(selected?.name)}</strong></div><div><span>模型</span><strong>${esc(model(selected?.model)?.name)}</strong></div><div><span>群聊策略</span><strong>仅响应 @ 机器人</strong></div></div><p class="section-note">这里的“完成”是演示状态，真实飞书尚未连接。</p></div>`;
    return (
      `<button class="back" data-action="nav" data-page="channels">${icon("arrow")}返回接入渠道</button>` +
      heading(
        "接入飞书机器人",
        "在一个流程里完成 Agent 绑定、应用凭证和事件配置。",
      ) +
      `<section class="panel wizard"><aside class="wizard-nav"><div class="wizard-title">飞书接入</div>${labels.map(([label, desc], i) => `<div class="step-nav ${w.step === i ? "active" : i < w.step ? "done" : ""}"><span class="step-number">${i < w.step ? icon("check") : i + 1}</span><div>${label}<div class="step-desc">${desc}</div></div></div>`).join("")}</aside><div class="wizard-main">${body}<footer class="wizard-footer">${w.step > 0 && w.step < 3 ? btn("上一步", "wizard-prev") : ""}<div class="right">${w.step < 3 ? btn("下一步", "wizard-next", "primary", (w.step === 1 && !w.checked) || (w.step === 2 && !w.published) ? "disabled" : "") : btn("返回渠道列表", "finish-feishu", "primary")}</div></footer></div></section>`
    );
  }
  function modelsPage() {
    const shown = models.filter(
      (m) =>
        (m.scope === "platform" || m.scope === current) &&
        (modelTab === "all" ||
          (modelTab === "platform" && m.scope === "platform") ||
          (modelTab === "project" && m.scope === current)),
    );
    return (
      heading(
        "模型服务",
        "平台公共模型统一维护，项目也能接入自己的模型服务。",
        btn(icon("plus") + "添加模型服务", "new-model", "primary"),
        "model services",
      ) +
      `<div class="tabs">${[
        ["all", "全部可选模型"],
        ["platform", "平台公共模型"],
        ["project", project().name + " · 自建模型"],
      ]
        .map(
          ([id, label]) =>
            `<button data-action="model-tab" data-id="${id}" class="${modelTab === id ? "active" : ""}">${esc(label)}</button>`,
        )
        .join(
          "",
        )}</div><div class="callout neutral space-bottom">${icon("shield")}<span>平台公共模型可供各项目选择。项目自建模型及其凭证仅归当前项目，其他项目无法选择。</span></div><div class="model-grid">${shown.map((m) => `<article class="panel model-card"><div class="card-head"><span class="provider ${m.provider === "DeepSeek" ? "deepseek" : ""}">${m.provider === "OpenAI" ? "O" : m.provider === "DeepSeek" ? "D" : "M"}</span><div><h3>${esc(m.name)}</h3><span class="model-description">${esc(m.provider)} · ${esc(m.model)}</span></div>${tag(m.ready ? "可选择" : "待配置", m.ready ? "green" : "amber")}</div><p class="model-description">${esc(m.note)}</p><div class="model-usage"><span>${m.scope === "platform" ? "平台公共模型" : "项目自建 · " + esc(project().name)}</span>${btn("管理", "manage-model", "ghost small", `data-id="${m.id}"`)}</div></article>`).join("")}</div><p class="section-note">演示数据中含多个模型状态，用于预览配置流程，并非真实供应商连通状态。</p>`
    );
  }
  function capabilitiesPage() {
    const filtered = projectCapabilities().filter(
      (c) => libraryTab === "all" || c.kind === libraryTab,
    );
    return (
      heading(
        "能力库",
        "先在项目里接入能力，再为各个 Agent 勾选需要使用的部分。",
        btn(icon("plus") + "添加能力", "new-capability", "primary"),
      ) +
      `<div class="capability-tabs">${[
        ["all", "全部能力"],
        ["skills", "Skills"],
        ["knowledge", "知识检索"],
        ["mcp", "MCP 服务"],
        ["execution", "CLI 与执行环境"],
      ]
        .map(
          ([id, label]) =>
            `<button data-action="library-tab" data-id="${id}" class="${libraryTab === id ? "active" : ""}">${label}</button>`,
        )
        .join(
          "",
        )}</div><div class="grid two">${filtered.map((c) => `<article class="panel library-card"><span class="agent-icon ${c.kind === "execution" ? "teal" : ""}">${icon(c.icon)}</span><div class="info"><h3>${esc(c.name)}</h3><p class="desc">${esc(c.description)}</p><p class="meta">${esc(c.meta)}</p></div>${btn("配置", "capability", "ghost small", `data-id="${c.id}"`)}</article>`).join("")}</div>`
    );
  }
  function sessionsPage() {
    const rows = (sessionTab === "schedules" ? schedules : sessions).filter(
      (s) => s.project === current,
    );
    return (
      heading(
        "会话与任务",
        "按来源和 Agent 查看上下文，追踪每次任务的执行过程。",
        sessionTab === "schedules"
          ? btn(icon("plus") + "新建定时任务", "new-schedule", "primary")
          : "",
      ) +
      `<div class="tabs">${[
        ["conversations", "会话"],
        ["runs", "任务记录"],
        ["schedules", "定时任务"],
      ]
        .map(
          ([id, label]) =>
            `<button data-action="session-tab" data-id="${id}" class="${sessionTab === id ? "active" : ""}">${label}</button>`,
        )
        .join(
          "",
        )}</div><div class="panel table-wrap"><table><thead><tr><th>${sessionTab === "schedules" ? "计划名称" : sessionTab === "runs" ? "任务" : "会话"}</th><th>Agent</th><th>${sessionTab === "schedules" ? "触发规则" : "来源"}</th><th>状态</th><th></th></tr></thead><tbody>${rows.map((s) => `<tr><td><strong>${esc(s.title)}</strong><div class="sub">${sessionTab === "schedules" ? "仅原型演示，不实际触发" : `${s.count} 条消息 · 演示记录`}</div></td><td>${esc(agentName(s.agent))}</td><td>${esc(s.source)}</td><td>${tag(s.state, s.state === "执行中" ? "purple" : s.state === "已取消" ? "" : "green")}</td><td>${btn("查看", "session-detail", "ghost small", `data-id="${s.id}"`)}</td></tr>`).join("") || `<tr><td colspan="5"><div class="empty">${icon("clock")}<p>还没有定时任务</p><p class="small">为 Agent 配置自动执行时间与任务内容。</p></div></td></tr>`}</tbody></table></div>`
    );
  }
  function settingsPage() {
    return (
      heading("项目设置", "管理项目基本信息、访问方式和高级选项。") +
      `<form class="panel" data-form="project-settings"><section class="editor-section"><h2>基本信息</h2><div class="fields two">${field("项目名称", "name", project().name, "", "text", true)}${field("项目说明", "description", project().description)}</div></section><div class="settings-list"><div class="settings-row"><div><h3>项目自建模型</h3><p>维护仅在当前项目使用的模型服务。</p></div>${btn("管理模型", "project-models")}</div><div class="settings-row"><div><h3>业务接入凭证</h3><p>为你的网页或业务系统生成专门的访问 Key。</p></div>${btn("查看接入方式", "access")}</div><div class="settings-row"><div><h3>密钥与高级资源</h3><p>管理已保存凭证、进程工具和 Webhook 输出等高级配置。</p></div>${btn("高级设置", "advanced")}</div></div><footer class="editor-footer"><span>项目内的会话和配置保持独立</span><button type="submit" class="btn primary">保存项目设置</button></footer></form>`
    );
  }

  function dialog() {
    const close = `<button class="icon-btn" data-action="close" aria-label="关闭弹窗">${icon("close")}</button>`;
    let title = "",
      body = "",
      footer = "",
      wide = false;
    if (modal.type === "architecture") {
      title = "服务拆分方案";
      wide = true;
      body = `<p class="desc">正式实现建议采用两个独立进程，保留同一个代码仓库，分别启动和部署。</p><div class="architecture-flow"><section class="service-box"><h3>cclow-web</h3><code>独立 Web 服务</code><ul><li>React 网页与后台控制台</li><li>项目、Agent、飞书接入流程</li><li>浏览器会话与 Web 接口编排</li><li>转发 API、SSE 与文件下载</li></ul></section><span class="connector">HTTP<br>＋ SSE</span><section class="service-box core"><h3>cclow-core</h3><code>独立 Agent 核心服务</code><ul><li>标准 API、租户和配置权限</li><li>Agent loop、工具和上下文</li><li>模型配置、公共模型授权</li><li>飞书 / Webhook 入站与投递</li><li>定时任务、MySQL 状态、执行环境</li></ul></section></div><div class="callout neutral">${icon("info")}<span>业务系统和 CLI 仍可直接使用 Core 的标准 API。Web 不直接读写 MySQL，也不维护另一份 Agent 状态。</span></div><p class="section-note">本页是待确认的架构方案；当前只交付交互原型，尚未进行生产服务拆分。</p>`;
      footer = btn("知道了", "close", "primary");
    }
    if (modal.type === "project") {
      title = "创建项目";
      body = `<p class="desc space-bottom">给新的 AI 应用一个独立工作空间，同时准备默认 Agent。</p><form id="project-create" data-form="new-project" class="fields">${field("项目名称", "name", "", "例如：产品支持助手", "text", true, 'placeholder="为项目取个名字"')}${field("项目说明", "description", "", "描述这个应用要解决什么问题。")}<label class="field"><span class="label">默认 Agent 使用的模型</span><select name="model">${options(
        models
          .filter((m) => m.scope === "platform" && m.ready)
          .map((m) => [m.id, m.name + " · 平台提供"]),
        "public-sol",
      )}</select><span class="hint">后续可以添加 Agent 或接入项目自建模型。</span></label></form>`;
      footer =
        btn("取消", "close") +
        '<button class="btn primary" type="submit" form="project-create">创建项目</button>';
    }
    if (modal.type === "picker") {
      title = "为 Agent 选择模型";
      body = `<p class="desc space-bottom">当前项目可使用平台公共模型和自己的模型。</p>${[
        "platform",
        "project",
      ]
        .map(
          (scope) =>
            `<h3 class="mini-heading ${scope === "project" ? "subheading" : ""}">${scope === "platform" ? "平台公共模型" : "项目自建模型"}</h3>${
              available()
                .filter((m) =>
                  scope === "platform"
                    ? m.scope === "platform"
                    : m.scope === current,
                )
                .map(
                  (m) =>
                    `<button class="model-choice ${draft.model === m.id ? "selected" : ""}" data-action="choose-model" data-id="${m.id}" ${!m.ready ? "disabled" : ""}><span class="provider">${m.provider === "OpenAI" ? "O" : "M"}</span><span class="info"><strong>${esc(m.name)}</strong><p>${esc(m.provider)} · ${esc(m.model)}</p></span>${m.ready ? (draft.model === m.id ? icon("check") : tag(scope === "platform" ? "平台" : "项目")) : tag("待配置", "amber")}</button>`,
                )
                .join("") ||
              '<p class="small muted">当前项目还没有自建模型。</p>'
            }`,
        )
        .join("")}`;
      footer = btn("取消", "close");
    }
    if (modal.type === "model") {
      const m = modal.id ? model(modal.id) : null;
      title = m ? "管理模型服务" : "添加模型服务";
      body = `<form id="model-form" data-form="model" class="fields"><div class="callout neutral">${icon("info")}<span>使用演示值体验填写流程，原型不保存真实 Key。</span></div><div class="fields two">${field("显示名称", "name", m?.name || "", "", "text", true, 'placeholder="例如：团队通用模型"')}<label class="field"><span class="label">归属</span><select name="scope">${options(
        [
          ["platform", "平台公共模型"],
          [current, project().name + " · 自建模型"],
        ],
        m?.scope || "platform",
      )}</select></label><label class="field"><span class="label">模型服务商</span><select name="provider" data-change="provider">${options(
        [
          ["OpenAI", "OpenAI 官方"],
          ["DeepSeek", "DeepSeek"],
          ["兼容服务", "其他兼容服务"],
        ],
        m?.provider || "OpenAI",
      )}</select></label>${field("模型名称", "model", m?.model || "gpt-6.1-sol", "", "text", true)}</div>${field("服务端点", "endpoint", m?.endpoint || "https://api.openai.com/v1", "服务商预设自动填写，可自行修改。", "url", true)}${field(m ? "替换 API Key（可选）" : "API Key", "key", "", "演示填写 demo-key 即可；正式保存后加密保管。", "password", !m, 'autocomplete="new-password" placeholder="演示值：demo-key"')}<details><summary>高级参数</summary><div class="fields two">${field("最大输出 Token", "maxOutput", "16384", "", "number")}${field("超时（秒）", "timeout", "120", "", "number")}</div></details></form><div class="actions section-gap">${btn("模拟连接检查", "model-probe")}</div>`;
      footer =
        btn("取消", "close") +
        '<button class="btn primary" type="submit" form="model-form">保存模型服务</button>';
    }
    if (modal.type === "web" || modal.type === "webhook") {
      const hook = modal.type === "webhook";
      title = hook ? "配置 Webhook" : "配置网页对话";
      body = `<form id="channel-form" data-form="channel" class="fields"><p class="desc">${hook ? "让业务事件触发一个明确的 Agent。" : "选择网页对话默认使用的 Agent。"}</p><label class="field"><span class="label">使用的 Agent</span><select name="agent">${options(
        project().agents.map((a) => [a.id, a.name]),
        project().agents[0]?.id,
      )}</select></label>${hook ? field("渠道名称", "name", "业务事件入口") : '<div class="callout neutral">' + icon("info") + "<span>每次新建对话都会绑定一个 Agent，已有会话继续使用原 Agent。</span></div>"}</form>`;
      footer =
        btn("取消", "close") +
        '<button class="btn primary" type="submit" form="channel-form">保存演示配置</button>';
    }
    if (modal.type === "capability") {
      const c = projectCapabilities().find((x) => x.id === modal.id);
      title = c ? "配置" + c.name : "添加能力";
      body = `<form id="capability-form" data-form="capability" class="fields"><p class="desc">${c ? esc(c.description) : "先接入项目，再选择哪些 Agent 可以使用。"}</p>${
        !c
          ? '<label class="field"><span class="label">能力类型</span><select name="kind">' +
            options(
              [
                ["mcp", "MCP 服务"],
                ["knowledge", "知识检索"],
                ["skills", "Skill"],
                ["execution", "CLI 与执行环境"],
              ],
              "mcp",
            ) +
            "</select></label>"
          : ""
      }${field("能力名称", "name", c?.name || "", "", "text", true)}${field(c?.kind === "skills" ? "服务端 Skill 目录" : c?.kind === "execution" ? "命令或环境名称" : "服务地址", "endpoint", c?.kind === "skills" ? "/skills/reports" : c?.kind === "execution" ? "隔离执行环境" : "https://tools.example.com", "正式版按能力类型提供专用字段，复杂项收进高级配置。", "text", true)}${field("访问凭证（可选）", "key", "", "请使用演示值。", "password", false, 'autocomplete="new-password"')}</form>`;
      footer =
        btn("取消", "close") +
        '<button class="btn primary" type="submit" form="capability-form">保存能力</button>';
    }
    if (modal.type === "session") {
      const s = [...sessions, ...schedules].find((x) => x.id === modal.id);
      title = esc(s?.title || "会话详情");
      body = `<div class="actions space-bottom">${tag(esc(s?.source || "网页"))}${tag(esc(agentName(s?.agent)))}${tag(esc(s?.state || "已完成"), "green")}</div><p class="desc">同一会话保留自己的消息、上下文与任务。</p><div class="timeline"><div><strong>收到用户消息</strong><p>演示输入已进入当前会话。</p></div><div><strong>Agent 调用模型与工具</strong><p>使用 ${esc(model(project().agents.find((a) => a.id === s?.agent)?.model)?.name || "GPT-6.1 Sol")}，按配置执行任务。</p></div><div><strong>${s?.state === "执行中" ? "正在生成回答" : s?.state === "已取消" ? "任务已取消" : "结果已保存"}</strong><p>这里展示演示时间线，不对应真实业务操作。</p></div></div>`;
      footer =
        (s?.state === "执行中"
          ? btn("停止演示任务", "stop-session", "", `data-id="${s.id}"`)
          : "") + btn("关闭", "close", "primary");
    }
    if (modal.type === "schedule") {
      title = "新建定时任务";
      body = `<form id="schedule-form" data-form="schedule" class="fields">${field("计划名称", "name", "", "例如：每日资料汇总", "text", true)}<label class="field"><span class="label">使用的 Agent</span><select name="agent">${options(
        project().agents.map((a) => [a.id, a.name]),
        project().agents[0]?.id,
      )}</select></label>${field("每天执行时间", "time", "09:00", "按 Asia/Shanghai 时区展示。", "time", true)}${field("让 Agent 完成什么？", "task", "", "描述需要定时执行的任务。", "text", true)}<div class="callout neutral">${icon("clock")}<span>原型仅预览计划，不会启动任何真实定时任务。</span></div></form>`;
      footer =
        btn("取消", "close") +
        '<button class="btn primary" type="submit" form="schedule-form">保存演示计划</button>';
    }
    if (modal.type === "access" || modal.type === "advanced") {
      const advanced = modal.type === "advanced";
      title = advanced ? "高级资源管理" : "业务系统接入";
      body = advanced
        ? `<p class="desc space-bottom">常用操作在对应配置流程中完成，少用的底层资源集中在这里。</p><div class="settings-list">${[
            ["已保存的密钥", "查看用途、替换凭证和停用。"],
            ["进程工具", "配置有输入输出约束的命令工具。"],
            ["Webhook 输出", "配置任务结果投递地址。"],
          ]
            .map(
              ([name, desc]) =>
                `<div class="settings-row"><div><h3>${name}</h3><p>${desc}</p></div>${btn("查看演示", "advanced-detail", "small", `data-title="${name}"`)}</div>`,
            )
            .join("")}</div>`
        : `<p class="desc space-bottom">将业务系统接到当前项目，运行权限与后台管理权限分别配置。</p><div class="code-box"><code>项目：${esc(project().name)}<br>可选 Agent：${project()
            .agents.map((a) => esc(a.name))
            .join(
              "、",
            )}<br>运行 Key：仅在实际签发时展示</code></div><p class="section-note">原型不会签发、显示或修改任何真实访问 Key。</p>`;
      footer = btn("关闭", "close", "primary");
    }
    if (modal.type === "advanced-detail") {
      title = esc(modal.title);
      body = `<p class="desc space-bottom">高级资源页面的入口预览。</p><div class="callout neutral">${icon("shield")}<span>这里保留现有核心的底层管理能力。常规接入不需要填写 Secret 引用或内部资源 ID。</span></div><p class="section-note">本轮重点确认项目、Agent、模型选择与飞书接入流程；高级表单细节尚未展开。</p>`;
      footer = btn("关闭", "close", "primary");
    }
    return `<div class="dialog-backdrop"><section class="dialog ${wide ? "wide" : ""}" role="dialog" aria-modal="true" aria-label="${title}"><header class="dialog-head"><h2>${title}</h2>${close}</header><div class="dialog-body">${body}</div><footer class="dialog-foot">${footer}</footer></section></div>`;
  }
  function syncAgent() {
    const f = $("#agent-form");
    if (!f || !draft) return;
    const data = new FormData(f);
    draft.name = String(data.get("name") || "");
    draft.description = String(data.get("description") || "");
    draft.prompt = String(data.get("prompt") || "");
    draft.caps = data.getAll("caps");
  }
  function syncFeishu() {
    const f = $("#feishu-form");
    if (!f || !wizard) return;
    const data = new FormData(f);
    wizard.appId = String(data.get("appId") || "");
    wizard.appSecret = String(data.get("appSecret") || "");
    wizard.token = String(data.get("token") || "");
    wizard.encrypt = String(data.get("encrypt") || "");
  }
  function openAgent(id, test = false) {
    const a = project().agents.find((x) => x.id === id);
    draft = a
      ? JSON.parse(JSON.stringify(a))
      : {
          id: "agent-" + Date.now(),
          name: "新 Agent",
          description: "",
          model: "public-sol",
          prompt: "",
          caps: [],
          web: false,
          feishu: false,
        };
    editorChat = [];
    page = "editor";
    modal = null;
    location.hash = "editor";
    render();
    window.scrollTo(0, 0);
    if (test) $('[name="text"]')?.focus();
  }
  function startFeishu(id) {
    wizard = {
      step: 0,
      agent: id || project().agents[0]?.id,
      appId: "",
      appSecret: "",
      token: "",
      encrypt: "",
      checked: false,
      published: false,
    };
    page = "wizard";
    modal = null;
    location.hash = "wizard";
    render();
    window.scrollTo(0, 0);
  }

  document.addEventListener("click", async (event) => {
    const el = event.target.closest("[data-action]");
    if (!el || el.disabled) return;
    event.preventDefault();
    const action = el.dataset.action,
      id = el.dataset.id;
    switch (action) {
      case "nav":
        route(el.dataset.page);
        return;
      case "reset":
        location.hash = "overview";
        location.reload();
        return;
      case "mobile":
        mobile = !mobile;
        render();
        return;
      case "architecture":
        modal = { type: "architecture" };
        break;
      case "close":
        modal = null;
        break;
      case "new-project":
        modal = { type: "project" };
        break;
      case "open-project":
        current = id;
        route("overview");
        return;
      case "new-agent":
        openAgent();
        return;
      case "edit-agent":
        openAgent(id);
        return;
      case "test-agent":
        openAgent(id, true);
        return;
      case "connect-agent":
        startFeishu(id);
        return;
      case "connect-draft":
        syncAgent();
        if (!project().agents.some((a) => a.id === draft.id)) {
          notify("请先保存 Agent，再接入渠道。");
          return;
        }
        startFeishu(draft.id);
        return;
      case "pick-model":
        syncAgent();
        modal = { type: "picker" };
        break;
      case "choose-model":
        draft.model = id;
        modal = null;
        break;
      case "start-feishu":
        startFeishu();
        return;
      case "fill-demo":
        wizard.appId = "cli_demo_application";
        wizard.appSecret = "demo-app-secret";
        wizard.token = "demo-verification-token";
        wizard.encrypt = "demo-encrypt-key";
        wizard.checked = false;
        break;
      case "check-feishu":
        syncFeishu();
        if (!$("#feishu-form").reportValidity()) return;
        wizard.checked = true;
        notify("演示检查通过。正式版本会获取机器人信息并验证凭证。");
        break;
      case "wizard-prev":
        syncFeishu();
        wizard.step = Math.max(0, wizard.step - 1);
        break;
      case "wizard-next":
        syncFeishu();
        wizard.step = Math.min(3, wizard.step + 1);
        break;
      case "copy-callback":
        try {
          await navigator.clipboard.writeText(callback());
          notify("已复制演示回调地址；当前尚未注册真实渠道。");
        } catch {
          notify("浏览器未允许复制，请选中地址手动复制。");
        }
        return;
      case "finish-feishu": {
        const a = project().agents.find((x) => x.id === wizard.agent);
        if (a) a.feishu = true;
        route("channels");
        notify("已完成本次接入演示，真实飞书配置未改变。");
        return;
      }
      case "model-tab":
        modelTab = id;
        break;
      case "project-models":
        modelTab = "project";
        route("models");
        return;
      case "new-model":
        modal = { type: "model" };
        break;
      case "manage-model":
        modal = { type: "model", id };
        break;
      case "model-probe":
        if (!$("#model-form").reportValidity()) return;
        notify("模拟连接检查通过，未向供应商发送请求。");
        return;
      case "web-config":
        modal = { type: "web" };
        break;
      case "webhook-config":
        modal = { type: "webhook" };
        break;
      case "library-tab":
        libraryTab = id;
        break;
      case "new-capability":
        modal = { type: "capability" };
        break;
      case "capability":
        modal = { type: "capability", id };
        break;
      case "session-tab":
        sessionTab = id;
        break;
      case "session-detail":
        modal = { type: "session", id };
        break;
      case "stop-session": {
        const s = sessions.find((x) => x.id === id);
        if (s) s.state = "已取消";
        notify("演示任务已停止。");
        break;
      }
      case "new-schedule":
        modal = { type: "schedule" };
        break;
      case "access":
        modal = { type: "access" };
        break;
      case "advanced":
        modal = { type: "advanced" };
        break;
      case "advanced-detail":
        modal = { type: "advanced-detail", title: el.dataset.title };
        break;
      default:
        return;
    }
    render();
  });
  document.addEventListener("change", (event) => {
    const el = event.target;
    if (el.closest("#agent-form")) syncAgent();
    if (el.closest("#feishu-form")) {
      syncFeishu();
      wizard.checked = false;
    }
    switch (el.dataset.change) {
      case "project":
        current = el.value;
        draft = null;
        wizard = null;
        route("overview");
        break;
      case "wizard-agent":
        wizard.agent = el.value;
        render();
        break;
      case "published":
        wizard.published = el.checked;
        render();
        break;
      case "provider": {
        const form = $("#model-form");
        form.elements.endpoint.value =
          el.value === "DeepSeek"
            ? "https://api.deepseek.com"
            : el.value === "OpenAI"
              ? "https://api.openai.com/v1"
              : "https://model.example.com/v1";
        form.elements.model.value =
          el.value === "DeepSeek"
            ? "deepseek-chat"
            : el.value === "OpenAI"
              ? "gpt-6.1-sol"
              : "your-model";
        break;
      }
    }
    // Credential edits invalidate a previous demo check immediately.
    if (el.closest("#feishu-form")) {
      const next = $("[data-action=wizard-next]");
      if (next) next.disabled = true;
      const check = $("[data-action=check-feishu]");
      if (check) {
        check.textContent = "模拟连接检查";
        check.classList.add("primary");
      }
    }
  });
  document.addEventListener("submit", (event) => {
    const form = event.target;
    event.preventDefault();
    if (!form.dataset.form) return;
    if (!form.reportValidity()) return;
    const data = new FormData(form),
      get = (name) => String(data.get(name) || "").trim();
    switch (form.dataset.form) {
      case "agent": {
        syncAgent();
        const i = project().agents.findIndex((a) => a.id === draft.id);
        if (i < 0) project().agents.push({ ...draft });
        else project().agents[i] = { ...draft };
        notify("Agent 配置已保存到本次演示。");
        render();
        break;
      }
      case "debug": {
        syncAgent();
        editorChat.push(
          { role: "user", text: get("text") },
          {
            role: "assistant",
            text: `你好，我是${draft.name}。当前选择的是${model(draft.model)?.name || "未选模型"}，可用能力有 ${draft.caps.length} 项。这是交互原型的演示回复，用于预览配置与调试流程。`,
          },
        );
        render();
        break;
      }
      case "new-project": {
        const id = "project-" + Date.now(),
          name = get("name");
        projects.push({
          id,
          name,
          description: get("description") || "新的 AI 项目",
          capabilities: capabilities.map((c) => ({ ...c })),
          agents: [
            {
              id: "assistant-" + id,
              name: "默认助手",
              description: "处理这个项目中的日常问题。",
              model: get("model"),
              prompt: "",
              caps: [],
              web: false,
              feishu: false,
            },
          ],
        });
        current = id;
        route("overview");
        notify("项目和默认 Agent 已创建（演示）。");
        break;
      }
      case "model": {
        const old = modal.id ? model(modal.id) : null;
        const value = {
          id: old?.id || "model-" + Date.now(),
          scope: get("scope"),
          name: get("name"),
          provider: get("provider"),
          model: get("model"),
          endpoint: get("endpoint"),
          ready: true,
          note:
            get("scope") === "platform"
              ? "平台统一提供，可被多个项目选择。"
              : "仅当前项目可使用。",
        };
        if (old) Object.assign(old, value);
        else models.push(value);
        modal = null;
        render();
        notify("模型服务已保存到演示数据；未保存 API Key。");
        break;
      }
      case "channel": {
        if (modal.type === "web") {
          for (const a of project().agents) a.web = a.id === get("agent");
        }
        modal = null;
        render();
        notify("已保存演示渠道配置，真实配置未改变。");
        break;
      }
      case "capability": {
        const old = projectCapabilities().find((c) => c.id === modal.id);
        if (old) old.name = get("name");
        else
          projectCapabilities().push({
            id: "cap-" + Date.now(),
            kind: get("kind"),
            name: get("name"),
            description: "新添加的项目能力（演示）。",
            meta: get("endpoint"),
            icon: "link",
          });
        modal = null;
        render();
        notify("能力配置已保存到本次演示。");
        break;
      }
      case "schedule":
        schedules.push({
          project: current,
          id: "schedule-" + Date.now(),
          title: get("name"),
          agent: get("agent"),
          source: "每天 " + get("time"),
          state: "演示计划",
          count: 0,
        });
        modal = null;
        render();
        notify("已保存演示计划，不会实际触发任务。");
        break;
      case "project-settings":
        project().name = get("name");
        project().description = get("description");
        render();
        notify("项目设置已更新（演示）。");
        break;
    }
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      if (modal) {
        modal = null;
        render();
      } else if (mobile) {
        mobile = false;
        render();
      }
    }
  });
  window.addEventListener("hashchange", () => {
    const next = location.hash.slice(1);
    if (next === page) return;
    if (
      [
        "projects",
        "overview",
        "agents",
        "channels",
        "models",
        "capabilities",
        "sessions",
        "settings",
      ].includes(next)
    ) {
      page = next;
      modal = null;
      render();
    }
  });
  const initial = location.hash.slice(1);
  if (
    [
      "projects",
      "overview",
      "agents",
      "channels",
      "models",
      "capabilities",
      "sessions",
      "settings",
    ].includes(initial)
  )
    page = initial;
  render();
})();
