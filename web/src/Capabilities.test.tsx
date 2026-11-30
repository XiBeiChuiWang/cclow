// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Api } from "./api";
import {
  SkillManagement,
  CLIManagement,
  CLIAccounts,
} from "./CapabilityManagement";
import { PublicResources, SharedSoftware } from "./PublicResources";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
const api = new Api("docs", "csrf-fixture");
test.each([
  { input: "", body: { id: "lark-cli" } },
  { input: "  1.2.3  ", body: { id: "lark-cli", version: "1.2.3" } },
])(
  "public CLI installation for '$input' follows the platform job and reloads shared inventory",
  async ({ input, body }) => {
    const writes: { path: string; body: unknown }[] = [];
    let installed = false;
    vi.stubGlobal("fetch", async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") {
        writes.push({ path, body: JSON.parse(String(init.body)) });
        if (path === "/admin/v1/cli-installations")
          return Response.json({
            id: "public-install",
            kind: "cli_install_shared",
            status: "queued",
          });
      }
      switch (path) {
        case "/admin/v1/cli-tools":
          return Response.json({ items: [], status: "unchecked" });
        case "/admin/v1/cli-tools/checks":
          return Response.json({
            items: installed
              ? [
                  {
                    id: "lark-cli@1.2.3",
                    name: "lark-cli",
                    command: ["/cli/bin/lark-cli"],
                    software_version: "1.2.3",
                    status: "available",
                  },
                ]
              : [],
            status: installed ? "checked" : "unchecked",
          });
        case "/admin/v1/management-jobs/public-install":
          installed = true;
          return Response.json({
            id: "public-install",
            kind: "cli_install_shared",
            status: "succeeded",
            logs: "已检测到安装的软件",
          });
        default:
          return Response.json({ items: [], has_more: false });
      }
    });
    render(<PublicResources api={new Api("", "csrf-fixture")} />);
    await screen.findByText("等待软件检查。");
    fireEvent.click(screen.getByRole("button", { name: "安装 lark-cli" }));
    const dialog = screen.getByRole("dialog", { name: "安装 lark-cli" });
    expect(writes).toHaveLength(0);
    fireEvent.change(within(dialog).getByLabelText(/指定版本/), {
      target: { value: input },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "开始安装" }));
    await screen.findByText("已检测到安装的软件");
    expect(await screen.findByText("1.2.3")).toBeTruthy();
    expect(writes).toEqual([
      { path: "/admin/v1/cli-installations", body },
      { path: "/admin/v1/cli-tools/checks", body: {} },
    ]);
  },
);

test("reopening public capabilities restores platform jobs and reads their global progress", async () => {
  const paths: string[] = [];
  const job = {
    id: "restored-install",
    kind: "cli_install_shared",
    status: "running",
  };
  let jobs: (typeof job)[] = [];
  vi.stubGlobal("fetch", async (path: string) => {
    paths.push(path);
    switch (path) {
      case "/admin/v1/cli-tools":
        return Response.json({ items: [], status: "unchecked" });
      case "/admin/v1/management-jobs?limit=10":
        return Response.json({
          items: jobs,
          has_more: !!jobs.length,
          next_cursor: jobs.length ? "older-jobs" : undefined,
        });
      case "/admin/v1/management-jobs/restored-install":
        return Response.json({
          ...job,
          status: "succeeded",
          logs: "installed before returning",
        });
      default:
        return Response.json({ items: [], has_more: false });
    }
  });
  const globalApi = new Api("", "csrf-fixture");
  const first = render(<PublicResources api={globalApi} />);
  await screen.findByText("等待软件检查。");
  first.unmount();
  jobs = [job];
  render(<PublicResources api={globalApi} />);
  fireEvent.click(await screen.findByText("最近的安装与导入任务"));
  fireEvent.click(
    screen.getByRole("button", { name: /公共 CLI 安装.*restored-install/ }),
  );
  await screen.findByText("installed before returning");
  expect(paths).toContain("/admin/v1/management-jobs/restored-install");
  expect(paths).not.toContain(
    "/admin/v1/management-jobs?limit=10&cursor=older-jobs",
  );
  expect(paths.every((path) => !path.includes("/tenants/"))).toBe(true);
});

test("the project software picker keeps version selection without offering an install action", async () => {
  vi.stubGlobal("fetch", async () =>
    Response.json({
      items: ["1.2.3", "1.2.4"].map((version) => ({
        id: `lark-cli@${version}`,
        name: "lark-cli",
        command: ["/cli/bin/lark-cli"],
        resolved_path: `/cli/versions/${version}/lark-cli`,
        software_version: version,
        status: "available",
      })),
      status: "checked",
    }),
  );
  const select = vi.fn();
  render(<SharedSoftware api={api} name="lark-cli" onSelect={select} />);
  const row = (await screen.findByText("1.2.3")).closest("article")!;
  expect(screen.getAllByRole("button", { name: "使用此版本" })).toHaveLength(2);
  expect(screen.queryByRole("button", { name: "安装 lark-cli" })).toBeNull();
  fireEvent.click(within(row).getByRole("button", { name: "使用此版本" }));
  expect(select).toHaveBeenCalledWith(
    expect.objectContaining({ software_version: "1.2.3" }),
  );
});

test("public Skills upload, preview, and publish a new revision without a selected project", async () => {
  const requests = vi.fn(async (path: string, init?: RequestInit) => {
    if (path === "/admin/v1/cli-tools")
      return Response.json({ items: [], status: "unchecked" });
    if (path === "/admin/v1/skills?limit=100")
      return Response.json({
        items: [
          { id: "guide", name: "guide", description: "公共指南", version: 2 },
        ],
      });
    if (path === "/admin/v1/skill-imports" && init?.body instanceof FormData)
      return Response.json({ id: "public-import", status: "queued" });
    if (path === "/admin/v1/management-jobs/public-import")
      return Response.json({
        id: "public-import",
        status: "succeeded",
        result: {
          candidates: [
            {
              name: "guide",
              description: "新版公共指南",
              path: ".",
              files: { "SKILL.md": "fixture" },
              content_version: "fixture",
            },
          ],
        },
      });
    if (path === "/admin/v1/skill-imports/public-import/skills")
      return Response.json({ id: "guide", version: 3 });
    return Response.json({}, { status: 404 });
  });
  vi.stubGlobal("fetch", requests);
  const user = userEvent.setup();
  render(<PublicResources api={new Api("", "csrf-fixture")} />);
  await screen.findByText("公共指南");
  await user.click(screen.getByRole("button", { name: "上传 Skill" }));
  await user.upload(
    screen.getByLabelText(/Skill 文件/),
    new File(["Skill content"], "SKILL.md"),
  );
  fireEvent.submit(
    screen.getByRole("button", { name: "解析文件" }).closest("form")!,
  );
  const replace = await screen.findByRole("checkbox", {
    name: "替换现有配置（版本 v2）",
  });
  const publish = screen.getByRole("button", { name: "发布所选 Skill" });
  expect(publish).toHaveProperty("disabled", true);
  await user.click(replace);
  await user.click(publish);
  await screen.findByText("Skill 已发布到公共库。");
  const submission = requests.mock.calls.find(
    ([path]) => path === "/admin/v1/skill-imports/public-import/skills",
  );
  expect(JSON.parse(String(submission?.[1]?.body))).toEqual({
    id: "guide",
    path: ".",
    expected_version: 2,
  });
  expect(requests.mock.calls.some(([path]) => path.includes("/tenants/"))).toBe(
    false,
  );
});

test("public GitHub import submits the repository, ref, and subdirectory at platform scope", async () => {
  const writes = fixture([
    { path: "skills/invalid/SKILL.md", message: "Skill requires frontmatter" },
  ]);
  render(<PublicResources api={new Api("", "csrf-fixture")} />);
  fireEvent.click(screen.getByRole("button", { name: "从 GitHub 导入" }));
  fireEvent.change(screen.getByLabelText("公开 GitHub 仓库地址"), {
    target: { value: "example/skills" },
  });
  fireEvent.change(screen.getByLabelText("分支、Tag 或 Commit"), {
    target: { value: "v2" },
  });
  fireEvent.change(screen.getByLabelText("仓库子目录"), {
    target: { value: "skills" },
  });
  fireEvent.click(screen.getByRole("button", { name: "解析仓库" }));
  await screen.findByRole("heading", { name: "选择要发布的 Skill" });
  expect(screen.getByText("未通过校验的 SKILL.md（1）")).toBeTruthy();
  expect(screen.getByText("skills/invalid/SKILL.md")).toBeTruthy();
  expect(writes[0]).toMatchObject({
    path: "/admin/v1/skill-imports",
    body: { repository: "example/skills", ref: "v2", path: "skills" },
  });
  expect(screen.queryByLabelText(/私有仓库凭证/)).toBeNull();
});

function fixture(skipped?: { path: string; message: string }[]) {
  const writes: { path: string; body: unknown; headers: Headers }[] = [];
  let installed = false,
    imported = false,
    connected = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      const method = init?.method || "GET";
      if (path.endsWith("/cli-tools"))
        return Response.json({
          status: "unchecked",
          items: [],
          node_id: "node",
          environment_id: "local",
          driver: "local",
        });
      if (method !== "GET") {
        const body =
          init?.body instanceof FormData
            ? init.body
            : JSON.parse(String(init?.body || "{}"));
        writes.push({ path, body, headers: new Headers(init?.headers) });
        if (path.endsWith("/skill-imports"))
          return Response.json({
            id: "import-1",
            status: "succeeded",
            kind: "skill_import",
            logs: "validated",
            result: {
              commit: "abcdef",
              skipped,
              candidates: [
                {
                  path: "skills/guide",
                  name: "guide",
                  description: "项目指南",
                  files: { "SKILL.md": "abc" },
                  content_version: "v1",
                },
              ],
            },
          });
        if (path.endsWith("/skill-imports/import-1/skills")) {
          imported = true;
          return Response.json({
            id: "guide",
            name: "guide",
            description: "项目指南",
            version: 1,
          });
        }
        if (path.endsWith("/cli-installations")) {
          installed = true;
          return Response.json({
            id: "install-1",
            status: "succeeded",
            kind: "cli_install",
            logs: "installed 1.0",
            result: { binding_id: "feishu-cli", actual_version: "1.0" },
          });
        }
        if (path.endsWith("/cli-connections")) {
          connected = true;
          return Response.json({
            id: "conn-1",
            provider_id: "tokens",
            mode: "project",
            label: "测试账号",
            status: "active",
          });
        }
      }
      const items = path.includes("/environments")
        ? [{ id: "local", driver: "local", version: 1 }]
        : path.includes("/cli-auth-providers")
          ? [{ id: "tokens", label: "Token 授权", kind: "static_env" }]
          : path.includes("/cli-connections")
            ? connected
              ? [
                  {
                    id: "conn-1",
                    provider_id: "tokens",
                    mode: "project",
                    label: "测试账号",
                    status: "active",
                  },
                ]
              : []
            : path.includes("/cli-bindings")
              ? installed
                ? [
                    {
                      id: "feishu-cli",
                      environment_id: "local",
                      command: ["/managed/lark-cli"],
                      version: 1,
                    },
                  ]
                : []
              : path.includes("/skills")
                ? imported
                  ? [
                      {
                        id: "guide",
                        name: "guide",
                        description: "项目指南",
                        version: 1,
                      },
                    ]
                  : []
                : [];
      return Response.json({ items, has_more: false });
    }),
  );
  return writes;
}
test("Skill upload previews validated candidates before applying into project", async () => {
  const writes = fixture();
  render(<SkillManagement api={api} />);
  fireEvent.click(screen.getByRole("button", { name: "上传 Skill" }));
  const file = new File(
    ["---\nname: guide\ndescription: Guide\n---\nHi"],
    "SKILL.md",
    { type: "text/markdown" },
  );
  await userEvent.upload(screen.getByLabelText(/Skill 文件/), file);
  fireEvent.submit(
    screen.getByRole("button", { name: "解析文件" }).closest("form")!,
  );
  expect(await screen.findByText("项目指南")).toBeTruthy();
  expect(writes).toHaveLength(1);
  expect((writes[0].body as FormData).get("file")).toBe(file);
  expect(writes[0].headers.get("X-CSRF-Token")).toBe("csrf-fixture");
  fireEvent.click(screen.getByRole("button", { name: "导入所选 Skill" }));
  await waitFor(() =>
    expect(
      writes.some((w) => w.path.endsWith("/skill-imports/import-1/skills")),
    ).toBe(true),
  );
  expect(
    writes.find((w) => w.path.endsWith("/skill-imports/import-1/skills"))?.body,
  ).toEqual({ path: "skills/guide", id: "guide" });
  expect(
    await screen.findByText("Skill 已导入项目，可在 Agent 中选择。"),
  ).toBeTruthy();
});
test("GitHub import submits explicit ref and subdirectory without server path", async () => {
  const writes = fixture();
  render(<SkillManagement api={api} />);
  fireEvent.click(screen.getByRole("button", { name: "从 GitHub 导入" }));
  fireEvent.change(screen.getByLabelText("GitHub 仓库地址"), {
    target: { value: "https://github.com/example/skills" },
  });
  fireEvent.change(screen.getByLabelText("分支、Tag 或 Commit"), {
    target: { value: "v2" },
  });
  fireEvent.change(screen.getByLabelText("仓库子目录"), {
    target: { value: "skills" },
  });
  fireEvent.click(screen.getByRole("button", { name: "解析仓库" }));
  await screen.findByText("项目指南");
  expect(writes[0].body).toEqual({
    repository: "https://github.com/example/skills",
    ref: "v2",
    path: "skills",
  });
});
test("CLI installation submits managed environment and reports actual result", async () => {
  const writes = fixture();
  render(<CLIManagement api={api} />);
  fireEvent.click(screen.getByRole("button", { name: "安装 CLI" }));
  fireEvent.change(screen.getByLabelText("CLI 名称"), {
    target: { value: "feishu-cli" },
  });
  await within(screen.getByLabelText("安装到执行环境")).findByText(
    "local · local",
  );
  fireEvent.change(screen.getByLabelText("安装到执行环境"), {
    target: { value: "local" },
  });
  fireEvent.change(screen.getByLabelText("软件包"), {
    target: { value: "@larksuite/cli" },
  });
  fireEvent.change(screen.getByLabelText(/可执行文件位置/), {
    target: { value: "node_modules/.bin/lark-cli" },
  });
  fireEvent.click(screen.getByRole("button", { name: "开始安装" }));
  expect(await screen.findByText("installed 1.0")).toBeTruthy();
  expect(writes[0].body).toEqual({
    id: "feishu-cli",
    environment_id: "local",
    kind: "npm",
    package: "@larksuite/cli",
    executable: "node_modules/.bin/lark-cli",
  });
});
test("static account submits credentials once and only renders connection state", async () => {
  const writes = fixture();
  render(<CLIAccounts api={api} />);
  fireEvent.click(screen.getByRole("button", { name: "添加授权账号" }));
  await screen.findByRole("option", { name: "Token 授权" });
  fireEvent.change(screen.getByLabelText("授权方式"), {
    target: { value: "tokens" },
  });
  fireEvent.change(screen.getByLabelText("账号名称"), {
    target: { value: "测试账号" },
  });
  fireEvent.change(screen.getByLabelText("变量名 1"), {
    target: { value: "BUSINESS_TOKEN" },
  });
  fireEvent.change(screen.getByLabelText("变量值 1"), {
    target: { value: "only-in-request" },
  });
  fireEvent.click(screen.getByRole("button", { name: "保存授权账号" }));
  await waitFor(() =>
    expect(screen.queryByDisplayValue("only-in-request")).toBeNull(),
  );
  expect(writes[0].body).toEqual({
    provider_id: "tokens",
    mode: "project",
    label: "测试账号",
    env: { BUSINESS_TOKEN: "only-in-request" },
  });
  expect(await screen.findByText("测试账号")).toBeTruthy();
  expect(document.body.textContent).not.toContain("only-in-request");
});

test("project tools expose installation, Skill import and accounts as separate workflows", async () => {
  fixture();
  const { Settings } = await import("./Settings");
  render(<Settings api={api} section="tools" />);
  expect(
    await screen.findByRole("button", { name: "上传 Skill" }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "从公共库选择" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /^CLI$/ }));
  expect(await screen.findByRole("button", { name: "安装 CLI" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "账号授权" }));
  expect(
    await screen.findByRole("button", { name: "添加授权账号" }),
  ).toBeTruthy();
});

test("interactive login sends one input value and leaves line framing to Core", async () => {
  const writes: { path: string; body: any }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") {
        writes.push({ path, body: JSON.parse(String(init.body)) });
        if (path.endsWith("/jobs"))
          return Response.json({
            id: "login-1",
            kind: "cli_login",
            status: "running",
          });
        return new Response(null, { status: 204 });
      }
      if (path.includes("/management-jobs/login-1"))
        return Response.json({
          id: "login-1",
          kind: "cli_login",
          status: "running",
        });
      return Response.json({
        items: path.includes("cli-auth-providers")
          ? [{ id: "profile", kind: "cli_profile", label: "登录命令" }]
          : path.includes("cli-connections")
            ? [
                {
                  id: "account-1",
                  provider_id: "profile",
                  mode: "project",
                  status: "pending",
                  label: "待登录账号",
                },
              ]
            : [],
        has_more: false,
      });
    }),
  );
  render(<CLIAccounts api={api} />);
  fireEvent.click(await screen.findByRole("button", { name: "登录授权" }));
  fireEvent.change(await screen.findByLabelText(/登录交互输入/), {
    target: { value: "one-time-code" },
  });
  fireEvent.click(screen.getByRole("button", { name: "发送输入" }));
  await waitFor(() =>
    expect(writes.find((w) => w.path.endsWith("/inputs"))?.body).toEqual({
      input: "one-time-code",
    }),
  );
  expect(screen.queryByDisplayValue("one-time-code")).toBeNull();
});

test("Feishu preset completes the official binary installer even when npm blocks lifecycle scripts", async () => {
  const writes = fixture();
  render(<CLIManagement api={api} />);
  fireEvent.click(screen.getByRole("button", { name: "安装 CLI" }));
  fireEvent.click(screen.getByRole("button", { name: "填入飞书 CLI 配置" }));
  await within(screen.getByLabelText("安装到执行环境")).findByText(
    "local · local",
  );
  fireEvent.change(screen.getByLabelText("安装到执行环境"), {
    target: { value: "local" },
  });
  fireEvent.click(screen.getByRole("button", { name: "开始安装" }));
  await screen.findByText("installed 1.0");
  expect(writes[0].body).toEqual({
    id: "lark-cli",
    environment_id: "local",
    kind: "command",
    install_command: [
      "/bin/sh",
      "-eu",
      "-c",
      "npm install --prefix . --no-audit --no-fund -- @larksuite/cli\nnode node_modules/@larksuite/cli/scripts/install.js",
    ],
    executable: "node_modules/.bin/lark-cli",
  });
});

test("completed management history remains expanded while its list refreshes", async () => {
  const { ManagementHistory } = await import("./ManagementJob");
  let reads = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      reads++;
      return Response.json({
        items: [
          {
            id: "history-job",
            kind: "cli_install",
            status: "succeeded",
            logs: "verified historical installation",
          },
        ],
        has_more: false,
      });
    }),
  );
  render(<ManagementHistory api={api} />);
  const summary = await screen.findByText("最近的安装与导入任务");
  fireEvent.click(summary);
  fireEvent.click(
    screen.getByRole("button", { name: /CLI 安装.*history-job/ }),
  );
  await waitFor(() => expect(reads).toBeGreaterThan(1));
  await screen.findByText("verified historical installation");
  expect(document.querySelector("details")?.open).toBe(true);
});
