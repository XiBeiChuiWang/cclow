import type { SSEEvent } from "./types";
export async function parseSSE(
  stream: ReadableStream<Uint8Array>,
  onEvent: (event: SSEEvent) => void,
): Promise<void> {
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let event = "message";
  let data: string[] = [];
  let id: string | undefined;
  const line = (value: string) => {
    if (!value) {
      if (data.length)
        onEvent({
          event,
          data: data.join("\n"),
          ...(id === undefined ? {} : { id }),
        });
      event = "message";
      data = [];
      id = undefined;
      return;
    }
    if (value.startsWith(":")) return;
    const colon = value.indexOf(":");
    const name = colon < 0 ? value : value.slice(0, colon);
    let content = colon < 0 ? "" : value.slice(colon + 1);
    if (content.startsWith(" ")) content = content.slice(1);
    if (name === "data") data.push(content);
    if (name === "event") event = content;
    if (name === "id" && !content.includes("\0")) id = content;
  };
  try {
    while (true) {
      const { value, done } = await reader.read();
      buffer += decoder.decode(value, { stream: !done });
      let newline: number;
      while ((newline = buffer.indexOf("\n")) >= 0) {
        line(buffer.slice(0, newline).replace(/\r$/, ""));
        buffer = buffer.slice(newline + 1);
      }
      if (done) break;
    }
  } finally {
    reader.releaseLock();
  }
}
