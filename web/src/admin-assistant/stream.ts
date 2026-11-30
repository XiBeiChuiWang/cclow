import { Api, ApiError } from "../api";
import { parseSSE } from "../sse";

export type AssistantMessage = { role: "user" | "assistant"; content: string };
export type AssistantActivity = {
  id: string;
  name: string;
  status: "running" | "succeeded" | "failed";
  message: string;
  job_id?: string;
  url?: string;
};

type Update =
  | { type: "ready" }
  | { type: "text"; id: string; text: string }
  | { type: "activity"; activity: AssistantActivity };

export const maxMessageBytes = 12 * 1024;
const encoder = new TextEncoder();
export const messageBytes = (text: string) => encoder.encode(text).length;

export function recentMessages(messages: AssistantMessage[]) {
  let bytes = 0;
  let start = messages.length;
  while (start > 0 && messages.length - start < 40) {
    bytes += messageBytes(messages[start - 1].content);
    if (bytes > 48 * 1024) break;
    start--;
  }
  return messages.slice(start);
}

const done = Symbol("assistant.done");

export async function streamAssistantTurn(
  api: Api,
  modelId: string,
  messages: AssistantMessage[],
  signal: AbortSignal,
  update: (event: Update) => void,
) {
  const response = await api.response("/admin/v1/assistant/turns", {
    method: "POST",
    headers: { Accept: "text/event-stream" },
    body: { model_id: modelId, messages: recentMessages(messages) },
    signal,
  });
  if (
    !response.body ||
    !/^text\/event-stream(?:;|$)/i.test(
      response.headers.get("content-type") || "",
    )
  ) {
    await response.body?.cancel().catch(() => {});
    throw new Error("配置助手返回了无效的回复。请检查服务状态。");
  }

  try {
    await parseSSE(response.body, ({ event, data }) => {
      signal.throwIfAborted();
      switch (event) {
        case "assistant.ready":
          update({ type: "ready" });
          break;
        case "assistant.text": {
          const { id, text } = JSON.parse(data);
          if (typeof id !== "string" || typeof text !== "string")
            throw new Error("配置助手返回了无效的回复内容。");
          update({ type: "text", id, text });
          break;
        }
        case "assistant.activity": {
          const { id, name, status, message, job_id, url } = JSON.parse(data);
          if (
            typeof id !== "string" ||
            typeof name !== "string" ||
            typeof message !== "string" ||
            (status !== "running" &&
              status !== "succeeded" &&
              status !== "failed")
          )
            throw new Error("配置助手返回了无效的活动信息。");
          update({
            type: "activity",
            activity: {
              id,
              name,
              status,
              message,
              job_id: typeof job_id === "string" ? job_id : undefined,
              url: typeof url === "string" ? url : undefined,
            },
          });
          break;
        }
        case "assistant.error": {
          const { code, message } = JSON.parse(data);
          throw new ApiError(
            0,
            code,
            typeof message === "string" ? message : "配置助手执行失败。",
          );
        }
        case "assistant.done":
          // The shared parser cancels the reader when the event consumer exits by throwing.
          throw done;
      }
    });
  } catch (error) {
    if (error === done) return;
    throw error;
  }
  throw new Error("回复连接中断，执行结果可能尚未确认。请查看已有进度。");
}
