// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { Api } from "./api";
import { Inspection, Monitor } from "./Monitor";
import { Workbench } from "./Workbench";
import type { Message } from "./types";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

test.each([
  ["requested", "模型未返回推理摘要。本次调用已请求摘要。"],
  ["disabled", "本次调用未开启推理摘要。"],
  ["unsupported", "当前模型协议未接入推理摘要。"],
])(
  "explains a missing reasoning summary when it was %s",
  async (status, message) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string) =>
        Response.json({
          items: path.includes("/model-attempts?")
            ? [
                {
                  id: "attempt",
                  model_id: "model",
                  status: "succeeded",
                  reasoning_summary_status: status,
                },
              ]
            : [],
          has_more: false,
        }),
      ),
    );
    render(
      <Inspection
        api={new Api("project", "csrf")}
        run={{
          id: "run",
          conversation_id: "debug-c",
          status: "succeeded",
          trigger_type: "debug",
          input: { content: [] },
          cancel_requested: false,
          created_at: new Date().toISOString(),
        }}
      />,
    );
    expect(await screen.findByText(message)).toBeTruthy();
  },
);

test("shows visible conversation messages and reconciles the streamed reply", async () => {
  window.location.hash = "/p/project/workbench?conversation=debug-c";
  const message = (
    seq: number,
    role: Message["role"],
    content: Message["content"],
    toolCalls?: Message["tool_calls"],
  ): Message => ({
    id: `msg-${seq}`,
    conversation_id: "debug-c",
    run_id: "run",
    role,
    seq: String(seq),
    content,
    tool_calls: toolCalls,
    created_at: "2026-11-28T00:00:00Z",
  });
  const toolCalls = [{ id: "call", name: "shell", arguments: "{}" }];
  const saved = [
    message(1, "user", [{ type: "file_ref", file_id: "uploaded-file" }]),
    message(2, "assistant", [{ type: "text", text: " \n " }], toolCalls),
    message(3, "tool", [{ type: "text", text: "Raw tool output" }]),
    message(
      4,
      "assistant",
      [{ type: "text", text: "Reading the file" }],
      toolCalls,
    ),
  ];
  let stream: ReadableStreamDefaultController<Uint8Array>;
  const send = async (type: string, seq: number, data: object) => {
    await act(async () => {
      stream.enqueue(
        new TextEncoder().encode(
          `event: ${type}\nid: debug-c:${seq}\ndata: ${JSON.stringify(data)}\n\n`,
        ),
      );
    });
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.includes("/events/stream"))
        return new Response(
          new ReadableStream<Uint8Array>({
            start(controller) {
              stream = controller;
              init?.signal?.addEventListener(
                "abort",
                () => controller.close(),
                {
                  once: true,
                },
              );
            },
          }),
          { headers: { "Content-Type": "text/event-stream" } },
        );
      if (path.includes("/snapshot"))
        return Response.json({
          conversation: { blocked: false },
          messages: saved.slice(1),
          pending_runs: [],
          last_event_id: "debug-c:4",
        });
      return Response.json({
        items: path.includes("/messages?") ? saved : [],
        has_more: false,
      });
    }),
  );
  render(<Workbench api={new Api("project", "csrf")} />);
  await screen.findByText("已连接");
  expect(screen.getByText("附件 · uploaded-file")).toBeTruthy();
  expect(screen.getByText("Reading the file")).toBeTruthy();
  expect(screen.getAllByRole("article")).toHaveLength(2);

  await send("message.committed", 5, {
    data: message(5, "assistant", [{ type: "text", text: "" }], toolCalls),
  });
  expect(screen.getAllByRole("article")).toHaveLength(2);

  await send("assistant.delta", 6, {
    message_id: "msg-7",
    run_id: "run",
    attempt_id: "attempt",
    delta_index: 0,
    text: "The result is ready",
  });
  expect(screen.getByText("Agent · 生成中")).toBeTruthy();
  expect(screen.getAllByRole("article")).toHaveLength(3);

  await send("message.committed", 7, {
    data: message(7, "assistant", [
      { type: "text", text: "The result is ready" },
    ]),
  });
  expect(screen.queryByText("Agent · 生成中")).toBeNull();
  expect(screen.getAllByText("The result is ready")).toHaveLength(1);
  expect(screen.getAllByRole("article")).toHaveLength(3);
});

test("keeps each turn's execution visible after a newer turn replies without tools", async () => {
  window.location.hash = "/p/project/workbench?conversation=debug-c";
  const content = (text: string) => [{ type: "text", text }];
  const message = (
    seq: number,
    run_id: string,
    role: string,
    text: string,
  ) => ({
    id: `msg-${seq}`,
    seq: String(seq),
    run_id,
    role,
    content: content(text),
    conversation_id: "debug-c",
    created_at: "2026-11-28T00:00:00Z",
  });
  const messages = [
    message(1, "reasoned", "user", "第一问"),
    message(2, "reasoned", "assistant", "第一条回答"),
    message(3, "used-tools", "user", "第二问"),
    {
      ...message(4, "used-tools", "assistant", ""),
      tool_calls: [{ id: "call", name: "shell", arguments: "{}" }],
    },
    message(5, "used-tools", "assistant", "第二条回答"),
    message(6, "latest", "user", "第三问"),
    message(7, "latest", "assistant", "第三条回答"),
  ];
  const runs = ["latest", "used-tools", "reasoned"].map((id) => ({
    id,
    status: "succeeded",
    trigger_type: "debug",
  }));
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (path.includes("/events/stream"))
        return new Response(new ReadableStream(), {
          headers: { "Content-Type": "text/event-stream" },
        });
      if (path.includes("/snapshot"))
        return Response.json({
          conversation: { blocked: false },
          messages,
          pending_runs: [],
          last_event_id: "debug-c:7",
        });
      const items = path.includes("/runs?")
        ? runs
        : path.includes("/messages?")
          ? messages
          : path.includes("/used-tools/tool-invocations")
            ? [
                {
                  id: "shell",
                  tool_name: "shell",
                  tool_call_id: "call",
                  state: "completed",
                  trace: { command: "ls reports", stdout: "november.csv" },
                  result: { exit_code: 0 },
                },
              ]
            : path.includes("/reasoned/model-attempts")
              ? [
                  {
                    id: "a1",
                    message_id: "msg-2",
                    attempt_number: 1,
                    reasoning_summary: "先核对月份",
                  },
                ]
              : path.includes("/used-tools/model-attempts")
                ? [
                    {
                      id: "later",
                      message_id: "msg-5",
                      reasoning_summary: "核对命令结果",
                    },
                  ]
                : [];
      return Response.json({ items, has_more: false });
    }),
  );
  render(<Workbench api={new Api("project", "csrf")} />);
  const third = await screen.findByText("第三问");
  const firstTrace = within(
    screen.getByText("第一问").closest(".debug-turn") as HTMLElement,
  );
  const secondTrace = within(
    screen.getByText("第二问").closest(".debug-turn") as HTMLElement,
  );
  const thirdTrace = within(third.closest(".debug-turn") as HTMLElement);
  expect(
    thirdTrace
      .getByRole("button", { name: "运行过程" })
      .getAttribute("aria-expanded"),
  ).toBe("true");
  expect(await thirdTrace.findByText("尚无工具执行")).toBeTruthy();
  expect(
    secondTrace.getByRole("button", { name: "运行过程 · 1 次工具调用" }),
  ).toBeTruthy();
  for (const trace of [firstTrace, secondTrace]) {
    fireEvent.click(trace.getByRole("button", { name: /运行过程/ }));
  }
  expect(await firstTrace.findByText("先核对月份")).toBeTruthy();
  const command = await secondTrace.findByText("ls reports");
  const summary = await secondTrace.findByText("核对命令结果");
  expect(
    command.compareDocumentPosition(summary) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(
    summary.compareDocumentPosition(secondTrace.getByText("第二条回答")) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(secondTrace.getByText("november.csv")).toBeTruthy();
  expect(screen.getByRole("combobox", { name: "查看运行" })).toHaveProperty(
    "value",
    "latest",
  );
});

test("read-only conversation history skips empty tool-call messages", async () => {
  const conversation = {
    id: "saved",
    title: "Saved conversation",
    status: "active",
    blocked: false,
    updated_at: "2026-11-28T00:00:00Z",
  };
  const messages = [
    {
      id: "tool-batch",
      role: "assistant",
      seq: "1",
      content: [{ type: "text", text: "" }],
      tool_calls: [{ id: "call", name: "shell", arguments: "{}" }],
    },
    {
      id: "user-file",
      role: "user",
      seq: "2",
      content: [{ type: "file_ref", file_id: "uploaded-file" }],
    },
    {
      id: "reply",
      role: "assistant",
      seq: "3",
      content: [{ type: "text", text: "The result is ready" }],
    },
  ].map((message) => ({
    ...message,
    conversation_id: conversation.id,
    run_id: "run",
    created_at: conversation.updated_at,
  }));
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.includes("/events/stream"))
        return new Response(
          new ReadableStream<Uint8Array>({
            start(controller) {
              init?.signal?.addEventListener(
                "abort",
                () => controller.close(),
                {
                  once: true,
                },
              );
            },
          }),
          { headers: { "Content-Type": "text/event-stream" } },
        );
      if (path.includes("/snapshot"))
        return Response.json({
          conversation,
          messages,
          pending_runs: [],
          last_event_id: "saved:3",
        });
      return Response.json({
        items: path.includes("/conversations?") ? [conversation] : [],
        has_more: false,
      });
    }),
  );
  render(<Monitor api={new Api("project", "csrf")} />);
  fireEvent.click(screen.getByRole("button", { name: "会话" }));
  fireEvent.click(
    await screen.findByRole("button", { name: conversation.title }),
  );
  expect(await screen.findByText("The result is ready")).toBeTruthy();
  expect(screen.getAllByRole("article")).toHaveLength(2);
  expect(screen.getByText("附件 · uploaded-file")).toBeTruthy();
});

test("tool lifecycle events update the workbench without a reasoning summary", async () => {
  window.location.hash = "/p/project/workbench?conversation=debug-c";
  const run = { id: "run", status: "waiting_tool", trigger_type: "debug" };
  const input = {
    id: "user-input",
    conversation_id: "debug-c",
    run_id: run.id,
    seq: "1",
    role: "user",
    content: [{ type: "text", text: "执行调试命令" }],
  };
  let stream: ReadableStreamDefaultController<Uint8Array>;
  let tools: object[] = [];
  const send = async (type: string, seq: number, data?: object) => {
    await act(async () => {
      stream.enqueue(
        new TextEncoder().encode(
          `event: ${type}\nid: debug-c:${seq}\ndata: ${JSON.stringify({ run_id: run.id, data })}\n\n`,
        ),
      );
    });
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (path.includes("events/stream"))
        return new Response(
          new ReadableStream<Uint8Array>({
            start(controller) {
              stream = controller;
            },
          }),
          { headers: { "Content-Type": "text/event-stream" } },
        );
      if (path.includes("/snapshot"))
        return Response.json({
          conversation: { blocked: false },
          messages: [input],
          pending_runs: [run],
          last_event_id: "debug-c:1",
        });
      const items = path.includes("/tool-invocations?")
        ? tools
        : path.includes("/runs?")
          ? [run]
          : [];
      return Response.json({ items, has_more: false });
    }),
  );
  render(<Workbench api={new Api("project", "csrf")} />);
  await screen.findByText("已连接");
  const trace = within(
    screen.getByText("执行调试命令").closest(".debug-turn") as HTMLElement,
  );
  await trace.findByText("尚无工具执行");
  const command = {
    id: "inv",
    tool_name: "shell",
    tool_call_id: "call-1",
    trace: { command: "printf ok" },
  };
  const note = (seq: number, text: string, call: string) => ({
    id: `note-${seq}`,
    conversation_id: "debug-c",
    run_id: run.id,
    seq: String(seq),
    role: "assistant",
    content: [{ type: "text", text }],
    tool_calls: [{ id: call, name: "shell", arguments: "{}" }],
  });
  await send("message.committed", 2, note(2, "先检查目录", "call-1"));
  tools = [{ ...command, state: "running" }];
  await send("tool.invocation_started", 3);
  expect(
    await screen.findByText("printf ok", {}, { timeout: 900 }),
  ).toBeTruthy();
  expect(screen.getByText("执行中")).toBeTruthy();
  const follows = (earlier: string, later: string) => {
    expect(
      screen
        .getByText(earlier)
        .compareDocumentPosition(screen.getByText(later)) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  };
  follows("先检查目录", "printf ok");
  await send("message.committed", 4, note(4, "接下来检查结果", "call-2"));
  const secondCommand = {
    id: "inv-2",
    tool_name: "shell",
    tool_call_id: "call-2",
    state: "running",
    trace: { command: "cat report.txt" },
  };
  tools.push(secondCommand);
  await send("tool.invocation_started", 5);
  await screen.findByText("cat report.txt");
  follows("printf ok", "接下来检查结果");
  follows("接下来检查结果", "cat report.txt");

  tools = [
    {
      ...secondCommand,
      state: "completed",
      result: { exit_code: 0 },
    },
    {
      ...command,
      state: "completed",
      result: { exit_code: 0 },
      trace: {
        ...command.trace,
        stdout: "done",
        stderr: "Command emitted a diagnostic",
        workspace_changes: {
          files: [{ path: "report.txt", change: "created" }],
        },
      },
    },
    {
      id: "read",
      tool_name: "skill_read",
      skill_name: "reports",
      state: "completed",
      result: { exit_code: 0 },
      trace: { skill_name: "reports", path: "SKILL.md" },
    },
    {
      id: "missing",
      tool_name: "shell",
      state: "completed",
      result: { exit_code: 127 },
      trace: { command: "missing-command", stderr: "command not found" },
    },
  ];
  await send("tool.invocation_finished", 6);
  expect(
    await screen.findByText("report.txt", {}, { timeout: 900 }),
  ).toBeTruthy();
  expect(screen.getByText("读取 Skill · reports")).toBeTruthy();
  expect(screen.getByText("done")).toBeTruthy();
  expect(screen.getByText("退出码 0 · 有错误输出")).toBeTruthy();
  expect(screen.getByText("Command emitted a diagnostic")).toBeTruthy();
  expect(screen.getByText("失败")).toBeTruthy();
  expect(screen.getByText("退出码 127")).toBeTruthy();
  expect(screen.getAllByText("printf ok")).toHaveLength(1);
  follows("printf ok", "接下来检查结果");
});

test("submits only real debug commands and cancels through management", async () => {
  const calls: { path: string; method: string; body: any }[] = [];
  let run: any;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      calls.push({
        path,
        method: init?.method || "GET",
        body:
          typeof init?.body === "string" ? JSON.parse(init.body) : init?.body,
      });
      if (path.includes("events/stream")) {
        const body = new ReadableStream<Uint8Array>({
          start(controller) {
            controller.enqueue(
              new TextEncoder().encode("event: stream.ready\ndata: {}\n\n"),
            );
            init?.signal?.addEventListener("abort", () => controller.close(), {
              once: true,
            });
          },
        });
        return new Response(body, {
          headers: { "Content-Type": "text/event-stream" },
        });
      }
      if (path.endsWith("/debug/conversations"))
        return Response.json(
          {
            id: "debug-c",
            agent_id: "assistant",
            binding_id: "_debug",
            purpose: "debug",
          },
          { status: 201 },
        );
      if (path.endsWith("/debug/conversations/debug-c/runs")) {
        run = {
          id: "debug-r",
          conversation_id: "debug-c",
          status: "running",
          trigger_type: "debug",
          input: { content: [] },
          created_at: new Date().toISOString(),
          cancel_requested: false,
        };
        return Response.json(run, { status: 202 });
      }
      if (path.endsWith("/runs/debug-r/cancellations")) {
        run = { ...run, status: "canceled", cancel_requested: true };
        return Response.json(run, { status: 202 });
      }
      if (path.includes("/snapshot"))
        return Response.json({
          conversation: { blocked: false },
          messages: [],
          pending_runs: run ? [run] : [],
          last_event_id: "debug-c:0",
        });
      if (path.includes("/agents?"))
        return Response.json({
          items: [
            { id: "assistant", model_ref: { scope: "platform", id: "m" } },
          ],
          has_more: false,
        });
      if (path.includes("/model-attempts?"))
        return Response.json({
          items: [
            {
              id: "a1",
              model_id: "model",
              attempt_number: 1,
              reasoning_summary: "先核对运行状态",
            },
          ],
          has_more: false,
        });
      if (path.includes("/runs?"))
        return Response.json({ items: run ? [run] : [], has_more: false });
      return Response.json({ items: [], has_more: false });
    }),
  );
  render(<Workbench api={new Api("project", "csrf")} />);
  await waitFor(() =>
    expect(
      (screen.getByLabelText("调试 Agent") as HTMLSelectElement).value,
    ).toBe("assistant"),
  );
  fireEvent.change(screen.getByLabelText("调试输入"), {
    target: { value: "请检查服务状态" },
  });
  fireEvent.click(screen.getByRole("button", { name: "发送" }));
  await screen.findByRole("button", { name: "停止任务" });
  expect(await screen.findByText("先核对运行状态")).toBeTruthy();
  expect(window.location.hash).toContain("conversation=debug-c");
  expect(
    calls.find((c) => c.path.endsWith("/debug/conversations/debug-c/runs"))
      ?.body.input.content[0].text,
  ).toBe("请检查服务状态");
  fireEvent.click(screen.getByRole("button", { name: "停止任务" }));
  await waitFor(() =>
    expect(
      calls.some((c) => c.path.endsWith("/runs/debug-r/cancellations")),
    ).toBe(true),
  );
  expect(calls.every((c) => c.path.startsWith("/admin/v1/"))).toBe(true);
});

test("restoring a saved debug conversation selects its bound Agent", async () => {
  window.location.hash = "/p/project/workbench?conversation=saved";
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.includes("events/stream"))
        return new Response(
          new ReadableStream({
            start(c) {
              init?.signal?.addEventListener("abort", () => c.close(), {
                once: true,
              });
            },
          }),
          { headers: { "Content-Type": "text/event-stream" } },
        );
      if (path.includes("/agents?"))
        return Response.json({
          items: [{ id: "first" }, { id: "other" }],
          has_more: false,
        });
      if (path.includes("/conversations?"))
        return Response.json({
          items: [{ id: "saved", agent_id: "other", title: "other debug" }],
          has_more: false,
        });
      if (path.includes("/snapshot"))
        return Response.json({
          conversation: { blocked: false },
          messages: [],
          last_event_id: "saved:0",
        });
      return Response.json({ items: [], has_more: false });
    }),
  );
  render(<Workbench api={new Api("project", "csrf")} />);
  await waitFor(() =>
    expect(
      (screen.getByLabelText("调试 Agent") as HTMLSelectElement).value,
    ).toBe("other"),
  );
});

for (const lost of ["conversation", "run"] as const) {
  test(`retries an ambiguous ${lost} response with the same command identities`, async () => {
    const creations: { key: string | null; body: any }[] = [];
    const submissions: { key: string | null; body: any }[] = [];
    let lostOnce = false;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          const call = {
            key: new Headers(init.headers).get("Idempotency-Key"),
            body: JSON.parse(String(init.body)),
          };
          const creation = path.endsWith("/debug/conversations");
          (creation ? creations : submissions).push(call);
          if (!lostOnce && (lost === "conversation") === creation) {
            lostOnce = true;
            throw new TypeError("response lost after acceptance");
          }
          return Response.json(
            creation
              ? { id: "debug-c", agent_id: "agent" }
              : {
                  id: "debug-r",
                  conversation_id: "debug-c",
                  status: "succeeded",
                },
          );
        }
        if (path.includes("/agents?"))
          return Response.json({ items: [{ id: "agent" }], has_more: false });
        if (path.includes("/snapshot"))
          return Response.json({
            conversation: { blocked: false },
            messages: [],
            last_event_id: "debug-c:0",
          });
        if (path.includes("events/stream"))
          return new Response(
            new ReadableStream({
              start(c) {
                init?.signal?.addEventListener("abort", () => c.close(), {
                  once: true,
                });
              },
            }),
            { headers: { "Content-Type": "text/event-stream" } },
          );
        return Response.json({ items: [], has_more: false });
      }),
    );
    render(<Workbench api={new Api("project", "csrf")} />);
    await waitFor(() =>
      expect(
        (screen.getByLabelText("调试 Agent") as HTMLSelectElement).value,
      ).toBe("agent"),
    );
    fireEvent.change(screen.getByLabelText("调试输入"), {
      target: { value: "perform one business task" },
    });
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    await screen.findByText("response lost after acceptance");
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    await waitFor(() =>
      expect(
        (screen.getByLabelText("调试输入") as HTMLTextAreaElement).value,
      ).toBe(""),
    );
    const attempts = lost === "conversation" ? creations : submissions;
    expect(attempts).toHaveLength(2);
    expect(attempts[0].key).toBeTruthy();
    expect(attempts[1]).toEqual(attempts[0]);
    expect(submissions.at(-1)?.body.source_request_id).toBeTruthy();
  });
}
