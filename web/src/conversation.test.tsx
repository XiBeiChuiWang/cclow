// @vitest-environment jsdom
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { Api } from "./api";
import { mergeDelta, useConversation } from "./useConversation";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("refreshes again when a terminal event arrives during an older refresh", async () => {
  let streamController!: ReadableStreamDefaultController<Uint8Array>;
  let resolveSecond!: (response: Response) => void;
  let queries = 0;
  vi.stubGlobal("fetch", vi.fn(async (path: string, options: RequestInit) => {
    if (path.includes('/events/stream')) return new Response(new ReadableStream({ start(c) { streamController = c; options.signal?.addEventListener('abort', () => c.error(new DOMException('abort','AbortError')), { once:true }); } }), { headers: { 'Content-Type': 'text/event-stream' } });
    if (path.startsWith('/v1/runs?')) {
      queries++;
      if (queries === 2) return new Promise<Response>(resolve => { resolveSecond = resolve; });
      return new Response(JSON.stringify({ items: [{ id: 'run', status: queries >= 3 ? 'succeeded' : 'running' }], has_more:false }));
    }
    return new Response(JSON.stringify(path.includes('/snapshot') ? { messages:[], pending_runs:[], conversation:{ blocked:false }, last_event_id:'c:0' } : { items:[], has_more:false }));
  }));
  const { result } = renderHook(() => useConversation(newApi, 'c'));
  await waitFor(() => expect(streamController).toBeDefined());
  const event = (type: string) => streamController.enqueue(new TextEncoder().encode(`event: ${type}\ndata: {"run_id":"run"}\n\n`));
  await act(async () => event('run.started'));
  await waitFor(() => expect(resolveSecond).toBeDefined());
  await act(async () => event('run.completed'));
  await act(async () => resolveSecond(new Response(JSON.stringify({ items:[{ id:'run', status:'running' }], has_more:false }))));
  await waitFor(() => expect(result.current.runs[0]?.status).toBe('succeeded'));
});
const newApi = new Api({ appKey: 'key' });

test("deduplicates transient deltas and ignores deltas after message commit", () => {
  const delta = {
    message_id: "m",
    run_id: "r",
    attempt_id: "a",
    delta_index: 0,
    text: "你",
  };
  const first = mergeDelta([], new Set(), delta);
  expect(mergeDelta(first, new Set(), delta)[0].text).toBe("你");
  const second = mergeDelta(first, new Set(), {
    ...delta,
    delta_index: 1,
    text: "好",
  });
  expect(second[0].text).toBe("你好");
  expect(mergeDelta([], new Set(["m"]), delta)).toEqual([]);
  expect(
    mergeDelta(second, new Set(), {
      ...delta,
      attempt_id: "retry",
      text: "新回答",
    })[0].text,
  ).toBe("新回答");
});
test("aborts the former workspace and never applies its late history response", async () => {
  let resolveOld!: (response: Response) => void;
  let oldSignal: AbortSignal | undefined;
  const oldSnapshot = new Promise<Response>((resolve) => {
    resolveOld = resolve;
  });
  const message = {
    id: "new-message",
    role: "assistant",
    run_id: "r",
    seq: "1",
    content: [{ type: "text", text: "新租户内容" }],
    created_at: "",
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, options: RequestInit) => {
      if (
        path.includes("/snapshot") &&
        new Headers(options.headers).get("Authorization") === "Bearer old"
      ) {
        oldSignal = options.signal!;
        return oldSnapshot;
      }
      if (path.includes("/events/stream"))
        return new Response(
          new ReadableStream({
            start(controller) {
              options.signal?.addEventListener(
                "abort",
                () =>
                  controller.error(new DOMException("aborted", "AbortError")),
                { once: true },
              );
            },
          }),
          { headers: { "Content-Type": "text/event-stream" } },
        );
      return new Response(
        JSON.stringify(
          path.includes("/snapshot")
            ? {
                messages: [message],
                pending_runs: [],
                conversation: { blocked: false },
                last_event_id: "c:1",
              }
            : { items: [], has_more: false },
        ),
      );
    }),
  );
  const oldApi = new Api({ appKey: "old" }),
    newApi = new Api({ appKey: "new" });
  const { result, rerender } = renderHook(
    ({ api }) => useConversation(api, "c"),
    { initialProps: { api: oldApi } },
  );
  await waitFor(() => expect(oldSignal).toBeDefined());
  rerender({ api: newApi });
  await waitFor(() =>
    expect(result.current.messages[0]?.id).toBe("new-message"),
  );
  expect(oldSignal!.aborted).toBe(true);
  await act(async () => {
    resolveOld(
      new Response(
        JSON.stringify({
          messages: [{ ...message, id: "old-message" }],
          pending_runs: [],
          conversation: { blocked: false },
          last_event_id: "c:1",
        }),
      ),
    );
  });
  expect(result.current.messages.map((v) => v.id)).toEqual(["new-message"]);
});
