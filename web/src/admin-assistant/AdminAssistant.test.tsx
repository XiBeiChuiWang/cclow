// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "../App";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function mockAdmin(turn: (options: RequestInit) => Response) {
  vi.stubGlobal("fetch", async (path: string, options: RequestInit) => {
    switch (path) {
      case "/console/session":
        return Response.json({ csrf_token: "assistant-csrf" });
      case "/admin/v1/info":
        return Response.json({ enabled_execution_drivers: [] });
      case "/admin/v1/tenants?limit=100":
        return Response.json({ items: [], has_more: false });
      case "/admin/v1/model-profiles?limit=100":
        return Response.json({
          items: [
            { id: "primary", model_id: "vendor-a", version: 1 },
            { id: "secondary", model_id: "vendor-b", version: 1 },
            { id: "retired", model_id: "vendor-c", version: 2, disabled: true },
          ],
          has_more: false,
        });
      case "/admin/v1/assistant/turns":
        return turn(options);
      default:
        return Response.json({}, { status: 404 });
    }
  });
}

const frame = (name: string, data: object) =>
  `event: assistant.${name}\ndata: ${JSON.stringify(data)}\n\n`;
const streamHeaders = { "Content-Type": "text/event-stream" };

async function openAssistant() {
  render(<App />);
  fireEvent.click(await screen.findByRole("link", { name: "配置助手" }));
  await screen.findByRole("heading", { name: "配置助手" });
  await screen.findByRole("option", { name: /secondary/ });
}

function send(content: string) {
  fireEvent.change(screen.getByLabelText("配置助手输入"), {
    target: { value: content },
  });
  fireEvent.click(screen.getByRole("button", { name: "发送" }));
}

test("changing a public model uses the selection on the next turn and retains visible chat history", async () => {
  const writes: RequestInit[] = [];
  mockAdmin((options) => {
    writes.push(options);
    return new Response(
      frame("text", {
        id: "message",
        text: writes.length === 1 ? "正在检查" : "已切换模型",
      }) +
        frame("activity", {
          id: "tool",
          name: "list_projects",
          status: "succeeded",
          message: "检查完成",
        }) +
        frame("done", {}),
      { headers: streamHeaders },
    );
  });
  await openAssistant();
  expect(screen.queryByRole("option", { name: /retired/ })).toBeNull();
  send("有哪些项目？");
  await screen.findByText("正在检查");
  fireEvent.change(screen.getByLabelText("公共模型"), {
    target: { value: "secondary" },
  });
  send("显示详情。");
  await screen.findByText("已切换模型");

  expect(writes.map(({ body }) => JSON.parse(String(body)))).toEqual([
    {
      model_id: "primary",
      messages: [{ role: "user", content: "有哪些项目？" }],
    },
    {
      model_id: "secondary",
      messages: [
        { role: "user", content: "有哪些项目？" },
        { role: "assistant", content: "正在检查" },
        { role: "user", content: "显示详情。" },
      ],
    },
  ]);
  expect(writes[0]).toMatchObject({
    method: "POST",
    credentials: "same-origin",
  });
  expect(new Headers(writes[0].headers).get("X-CSRF-Token")).toBe(
    "assistant-csrf",
  );
  expect(screen.getByText("正在检查")).toBeTruthy();
});

test("activity updates preserve their position and authorization links only come from safe activity URLs", async () => {
  const authorization =
    "https://connect.example.com/connect/v1/sessions/cliauth_1?token=abc";
  mockAdmin(
    () =>
      new Response(
        [
          frame("ready", { model_id: "primary" }),
          frame("text", { id: "first", text: "**开始检查**" }),
          frame("activity", {
            id: "install",
            name: "install_cli",
            status: "running",
            message: "安装中",
          }),
          frame("text", {
            id: "second",
            text: `| 软件 | 版本 |\n| --- | --- |\n| CLI | 1.2.3 |\n\n[模型生成的链接](${authorization})`,
          }),
          frame("activity", {
            id: "install",
            name: "install_cli",
            status: "succeeded",
            message: "安装完成",
            job_id: "job-1",
          }),
          frame("activity", {
            id: "auth",
            name: "authorize_cli",
            status: "succeeded",
            message: "请完成授权",
            url: authorization,
          }),
          frame("activity", {
            id: "invalid",
            name: "authorize_cli",
            status: "failed",
            message: "授权失败",
            url: "javascript:alert(1)",
          }),
          frame("done", {}),
        ].join(""),
        { headers: streamHeaders },
      ),
  );
  await openAssistant();
  send("安装并授权 CLI");
  const transcript = within(screen.getByRole("log"));
  const installed = await transcript.findByText("安装完成");
  expect(transcript.getByText("install_cli")).toBeTruthy();
  const table = transcript.getByRole("table");
  expect(transcript.queryByText("安装中")).toBeNull();
  expect(transcript.getByText("开始检查").tagName).toBe("STRONG");
  expect(
    installed.compareDocumentPosition(table) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(transcript.getAllByRole("link")).toHaveLength(1);
  const link = transcript.getByRole("link", { name: "打开授权页面" });
  expect(link.getAttribute("href")).toBe(authorization);
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
});

test("an interrupted stream retains progress without resubmitting a configuration turn", async () => {
  const writes: RequestInit[] = [];
  mockAdmin((options) => {
    writes.push(options);
    return new Response(
      frame("activity", {
        id: "working",
        name: "install_cli",
        status: "running",
        message: "公共 CLI 安装已提交",
        job_id: "job-1",
      }),
      { headers: streamHeaders },
    );
  });
  await openAssistant();
  send("安装公共 CLI");
  await screen.findByRole("alert");
  expect(screen.getByText("公共 CLI 安装已提交")).toBeTruthy();
  expect(screen.getByText("结果待确认")).toBeTruthy();
  expect(writes).toHaveLength(1);
});

test("stopping a turn aborts its request and permits a new message", async () => {
  const writes: RequestInit[] = [];
  mockAdmin((options) => {
    writes.push(options);
    if (writes.length > 1)
      return new Response(
        frame("text", { id: "continuation", text: "已继续" }) +
          frame("done", {}),
        { headers: streamHeaders },
      );
    return new Response(
      new ReadableStream({
        start(controller) {
          controller.enqueue(
            new TextEncoder().encode(frame("ready", { model_id: "primary" })),
          );
          options.signal?.addEventListener("abort", () =>
            controller.error(options.signal?.reason),
          );
        },
      }),
      { headers: streamHeaders },
    );
  });
  await openAssistant();
  send("查看项目");
  await screen.findByText("正在处理…");
  fireEvent.click(screen.getByRole("button", { name: "停止回复" }));
  expect(writes[0].signal?.aborted).toBe(true);
  await screen.findByRole("button", { name: "发送" });
  send("继续了解配置");
  expect(await screen.findByText("已继续")).toBeTruthy();
  expect(writes).toHaveLength(2);
});

test("a large multibyte draft provides feedback before posting", async () => {
  const turn = vi.fn(
    () => new Response(frame("done", {}), { headers: streamHeaders }),
  );
  mockAdmin(turn);
  await openAssistant();
  send("字".repeat(4097));
  expect(screen.getByRole("alert").textContent).toContain("12 KiB");
  expect(screen.getByRole("button", { name: "发送" })).toHaveProperty(
    "disabled",
    true,
  );
  expect(turn).not.toHaveBeenCalled();
});

test("when chat history reaches the size limit a new turn sends a recent suffix of whole messages", async () => {
  const writes: RequestInit[] = [];
  const long = "字".repeat(4000);
  mockAdmin((options) => {
    writes.push(options);
    return new Response(
      frame("text", { id: "response", text: `${writes.length}${long}` }) +
        frame("done", {}),
      { headers: streamHeaders },
    );
  });
  await openAssistant();
  send(`A${long}`);
  await screen.findByText(`1${long}`);
  send(`B${long}`);
  await screen.findByText(`2${long}`);
  send(`C${long}`);
  await screen.findByText(`3${long}`);
  expect(JSON.parse(String(writes[2].body)).messages).toEqual([
    { role: "assistant", content: `1${long}` },
    { role: "user", content: `B${long}` },
    { role: "assistant", content: `2${long}` },
    { role: "user", content: `C${long}` },
  ]);
});
