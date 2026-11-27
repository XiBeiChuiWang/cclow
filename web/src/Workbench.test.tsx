// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { Api } from "./api";
import { Workbench } from "./Workbench";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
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
