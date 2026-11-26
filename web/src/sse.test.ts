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
