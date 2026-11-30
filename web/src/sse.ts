import type { SSEEvent } from "./types";
export async function parseSSE(
  stream: ReadableStream<Uint8Array>,
  onEvent: (event: SSEEvent) => void,
): Promise<void> {
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let skipLF = false;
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
      if (skipLF && buffer.length) {
        if (buffer.startsWith("\n")) buffer = buffer.slice(1);
        skipLF = false;
      }
      let newline: number;
      while ((newline = buffer.search(/[\r\n]/)) >= 0) {
        const cr = buffer[newline] === "\r";
        line(buffer.slice(0, newline));
        buffer = buffer.slice(newline + 1);
        if (cr) {
          if (buffer.startsWith("\n")) buffer = buffer.slice(1);
          else if (!buffer.length) skipLF = true;
        }
      }
      if (done) break;
    }
  } catch (error) {
    // Releasing a reader alone leaves the HTTP subscription open. Cleanup must
    // also cover exceptions thrown by the frame consumer (e.g. stream.error).
    await reader.cancel().catch(() => {});
    throw error;
  } finally {
    reader.releaseLock();
  }
}
