// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { Api } from "./api";
import { Chat } from "./Chat";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
const conv = {
  id: "conv-1",
  title: "测试对话",
  tenant_id: "docs",
  agent_id: "assistant",
  binding_id: "web",
  status: "active",
  blocked: false,
  seq: "0",
  updated_at: "2026-11-26T00:00:00Z",
};
function server(status?: string, stopResponse?: Promise<Response>) {
  const writes: { path: string; body: any }[] = [];
  const runs: unknown[] = status
    ? [
        {
          id: "run-1",
          conversation_id: "conv-1",
          status,
          cancel_requested: status === "canceling",
          input: { content: [] },
          created_at: "",
        },
      ]
    : [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: string, options: RequestInit = {}) => {
      const path = input.split("?")[0];
      if (options.method === "POST")
        writes.push({ path, body: JSON.parse(options.body as string) });
      if (path.endsWith("/cancellations") && stopResponse) return stopResponse;
      if (path.endsWith("/runs") && options.method === "POST")
        runs.push({
          id: "run-1",
          conversation_id: "conv-1",
          status: "running",
          input: { content: [{ type: "text", text: "你好" }] },
          created_at: "",
        });
      const data =
        path === "/v1/catalog/agents"
          ? {
              items: [{ id: "assistant", binding_ids: ["web"] }],
              has_more: false,
            }
          : path === "/v1/conversations" && options.method === "POST"
            ? conv
            : path === "/v1/conversations"
              ? {
                  items: status
                    ? [conv, { ...conv, id: "conv-2", title: "另一个对话" }]
                    : [],
                  has_more: false,
                }
              : path.endsWith("/snapshot")
                ? {
                    conversation: conv,
                    messages: [],
                    pending_runs: [],
                    last_event_id: "conv-1:0",
                  }
                : path.endsWith("/runs") && options.method === "POST"
                  ? runs.at(-1)
                  : path === "/v1/runs"
                    ? {
                        items: input.includes("conversation_id=conv-2")
                          ? []
                          : runs,
                        has_more: false,
                      }
                    : { items: [], has_more: false };
      if (path.endsWith("/events/stream"))
        return new Response(new ReadableStream({ start() {} }), {
          headers: { "Content-Type": "text/event-stream" },
        });
      return new Response(JSON.stringify(data), {
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return writes;
}
test("shows a connection entry before a credential is supplied", () => {
  render(<Chat api={new Api({})} onConnect={() => {}} />);
  expect(screen.getByRole("button", { name: "连接 Agent 服务" })).toBeTruthy();
});

test.each(["waiting_tool", "canceling"])(
  "keeps %s tasks visible with the correct Stop availability",
  async (status) => {
    server(status);
    render(<Chat api={new Api({ appKey: "app" })} onConnect={() => {}} />);
    fireEvent.click(await screen.findByRole("button", { name: /测试对话/ }));
    const stop = await screen.findByRole("button", { name: "停止任务" });
    expect((stop as HTMLButtonElement).disabled).toBe(status === "canceling");
  },
);

test.each([200, 500])(
  "does not apply a late cancellation response (%s) to another conversation",
  async (status) => {
    let resolveStop!: (response: Response) => void;
    const stopResponse = new Promise<Response>((resolve) => {
      resolveStop = resolve;
    });
    server("running", stopResponse);
    render(<Chat api={new Api({ appKey: "app" })} onConnect={() => {}} />);
    fireEvent.click(await screen.findByRole("button", { name: /测试对话/ }));
    fireEvent.click(await screen.findByRole("button", { name: "停止任务" }));
    fireEvent.click(screen.getByRole("button", { name: /另一个对话/ }));
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "停止任务" })).toBeNull(),
    );
    await act(async () =>
      resolveStop(
        new Response(
          JSON.stringify(
            status === 200 ? {} : { detail: "old conversation failure" },
          ),
          { status },
        ),
      ),
    );
    expect(screen.queryByRole("button", { name: "停止任务" })).toBeNull();
    expect(screen.queryByText("old conversation failure")).toBeNull();
  },
);
test("creates a real conversation and run, then cancels the accepted run", async () => {
  const writes = server();
  render(<Chat api={new Api({ appKey: "app" })} onConnect={() => {}} />);
  await screen.findByText("assistant", { selector: "option" });
  fireEvent.change(screen.getByPlaceholderText("向 Agent 发送消息…"), {
    target: { value: "你好" },
  });
  fireEvent.click(screen.getByRole("button", { name: "发送消息" }));
  await waitFor(() =>
    expect(writes.some((v) => v.path.endsWith("/runs"))).toBe(true),
  );
  expect(
    writes.find((v) => v.path === "/v1/conversations")?.body,
  ).toMatchObject({ agent_id: "assistant", binding_id: "web" });
  expect(writes.find((v) => v.path.endsWith("/runs"))?.body.input).toEqual({
    content: [{ type: "text", text: "你好" }],
  });
  fireEvent.click(await screen.findByRole("button", { name: "停止任务" }));
  await waitFor(() =>
    expect(writes.some((v) => v.path === "/v1/runs/run-1/cancellations")).toBe(
      true,
    ),
  );
});
