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
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
const api = new Api("docs", "csrf-fixture");
function fixture() {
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
