import { expect, test } from "vitest";
import { parseSSE } from "./sse";
import type { SSEEvent } from "./types";

test("decodes UTF-8 split at every byte, CRLF and multiline data without inheriting IDs", async () => {
  const bytes = new TextEncoder().encode(
    ': heartbeat\r\nid: c:7\r\nevent: message.committed\r\ndata: 中文\r\ndata: 第二行\r\n\r\nevent: message.delta\ndata: {"text":"你好"}\n\n',
  );
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      for (const b of bytes) c.enqueue(new Uint8Array([b]));
      c.close();
    },
  });
  const events: SSEEvent[] = [];
  await parseSSE(stream, (e) => {
    events.push(e);
  });
  expect(events).toEqual([
    { event: "message.committed", data: "中文\n第二行", id: "c:7" },
    { event: "message.delta", data: '{"text":"你好"}' },
  ]);
});

test("parses CR, LF and split CRLF without dispatching unfinished frames", async () => {
  const bytes = new TextEncoder().encode(
    'id: c:8\revent: message.committed\rdata: 完整\r\r' +
      'event: assistant.delta\r\ndata: 片段\r\n\r\n' +
      'data: 下一帧\n\n' +
      'data: 尚未结束\n',
  );
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      for (const b of bytes) c.enqueue(new Uint8Array([b]));
      c.close();
    },
  });
  const events: SSEEvent[] = [];
  await parseSSE(stream, (e) => events.push(e));
  expect(events).toEqual([
    { event: "message.committed", data: "完整", id: "c:8" },
    { event: "assistant.delta", data: "片段" },
    { event: "message", data: "下一帧" },
  ]);
});

test("cancels the source and releases its reader when a consumer rejects a frame", async () => {
  const original = new Error("reconnect required");
  let canceled = false;
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(new TextEncoder().encode('event: stream.error\ndata: {}\n\n'));
    },
    cancel() {
      canceled = true;
      throw new Error("cleanup must not mask original failure");
    },
  });
  await expect(
    parseSSE(stream, () => {
      throw original;
    }),
  ).rejects.toBe(original);
  expect(canceled).toBe(true);
  expect(stream.locked).toBe(false);
});
