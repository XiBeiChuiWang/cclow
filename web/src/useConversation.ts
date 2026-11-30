import { useEffect, useMemo, useRef, useState } from "react";
import { Api, ApiError, errorText } from "./api";
import { parseSSE } from "./sse";
import type { Message, Run, Snapshot } from "./types";

export interface Draft {
  message_id: string;
  run_id: string;
  attempt_id: string;
  delta_index: number;
  text: string;
  incomplete?: boolean;
}
export function mergeDelta(
  drafts: Draft[],
  committed: Set<string>,
  delta: Draft,
): Draft[] {
  if (committed.has(delta.message_id)) return drafts;
  const old = drafts.find((v) => v.message_id === delta.message_id);
  if (
    old &&
    old.attempt_id === delta.attempt_id &&
    old.delta_index >= delta.delta_index
  )
    return drafts;
  return [
    ...drafts.filter(
      (v) =>
        v.message_id !== delta.message_id &&
        (v.run_id !== delta.run_id || v.attempt_id === delta.attempt_id),
    ),
    {
      ...delta,
      text:
        old?.attempt_id === delta.attempt_id
          ? old.text + delta.text
          : delta.text,
      incomplete:
        old?.attempt_id === delta.attempt_id
          ? old.incomplete || delta.delta_index > old.delta_index + 1
          : delta.delta_index > 0,
    },
  ];
}
const mergeMessages = (old: Message[], incoming: Message[]) =>
  [...new Map([...old, ...incoming].map((v) => [v.id, v])).values()].sort(
    (a, b) =>
      BigInt(a.seq) < BigInt(b.seq)
        ? -1
        : BigInt(a.seq) > BigInt(b.seq)
          ? 1
          : 0,
  );
export function useConversation(api: Api, id: string) {
  const [messages, setMessages] = useState<Message[]>([]),
    [runs, setRuns] = useState<Run[]>([]),
    [drafts, setDrafts] = useState<Draft[]>([]),
    [summaries, setSummaries] = useState<Draft[]>([]);
  const transcript = useMemo(
    () =>
      messages.filter(
        ({ role, content }) =>
          (role === "user" || role === "assistant") &&
          content?.some(
            (block) =>
              (block.type === "text" && block.text?.trim()) ||
              (block.type === "file_ref" && block.file_id),
          ),
      ),
    [messages],
  );
  const [blocked, setBlocked] = useState(false),
    [loading, setLoading] = useState(false),
    [error, setError] = useState("");
  const [stream, setStream] = useState(""),
    [generation, reload] = useState(0);
  const [toolUpdate, setToolUpdate] = useState<{
    runId?: string;
    id: string;
  }>();
  const generationRef = useRef(0);
  useEffect(() => {
    const controller = new AbortController(),
      signal = controller.signal;
    const identity = ++generationRef.current;
    const alive = () => !signal.aborted && identity === generationRef.current;
    setMessages([]);
    setRuns([]);
    setDrafts([]);
    setSummaries([]);
    setToolUpdate(undefined);
    setError("");
    setStream("");
    setBlocked(false);
    setLoading(!!id);
    if (!id) return () => controller.abort();
    let refreshTimer: ReturnType<typeof setTimeout> | undefined;
    let refreshInFlight = false;
    let refreshAgain = false;
    const committed = new Set<string>();
    const refresh = async (history = false) => {
      const [snapshot, runPage, historyItems] = await Promise.all([
        api.request<Snapshot>(
          api.projectPath(`/conversations/${id}/snapshot?limit=100`),
          {
            signal,
          },
        ),
        api.all<Run>(
          api.projectPath(
            `/runs?conversation_id=${encodeURIComponent(id)}&limit=100`,
          ),
          signal,
        ),
        history
          ? api.all<Message>(
              api.projectPath(`/conversations/${id}/messages?limit=100`),
              signal,
            )
          : Promise.resolve([]),
      ]);
      if (!alive()) return "";
      const items = mergeMessages(historyItems, snapshot.messages);
      items.forEach((v) => committed.add(v.id));
      setMessages((old) => mergeMessages(old, items));
      setRuns(runPage);
      setBlocked(snapshot.conversation.blocked);
      setDrafts((old) => old.filter((v) => !committed.has(v.message_id)));
      setLoading(false);
      return snapshot.last_event_id;
    };
    const scheduleRefresh = () => {
      if (refreshInFlight) {
        refreshAgain = true;
        return;
      }
      if (refreshTimer) return;
      refreshTimer = setTimeout(async () => {
        refreshTimer = undefined;
        refreshInFlight = true;
        try {
          await refresh();
        } catch (e) {
          if (alive()) setError(errorText(e));
        } finally {
          refreshInFlight = false;
          if (refreshAgain && alive()) {
            refreshAgain = false;
            scheduleRefresh();
          }
        }
      }, 120);
    };
    const wait = (ms: number) =>
      new Promise<void>((resolve) => {
        const onAbort = () => {
          clearTimeout(timer);
          resolve();
        };
        const timer = setTimeout(() => {
          signal.removeEventListener("abort", onAbort);
          resolve();
        }, ms);
        signal.addEventListener("abort", onAbort, { once: true });
      });
    void (async () => {
      let retry = 0;
      while (alive()) {
        let connectedAt: number | undefined;
        try {
          const cursor = await refresh(true);
          if (!alive()) break;
          const response = await api.response(
            api.projectPath(`/conversations/${id}/events/stream`),
            {
              signal,
              headers: {
                Accept: "text/event-stream",
                ...(cursor ? { "Last-Event-ID": cursor } : {}),
              },
            },
          );
          if (
            !response.body ||
            !response.headers.get("Content-Type")?.includes("text/event-stream")
          ) {
            await response.body?.cancel().catch(() => {});
            throw new Error("服务未返回事件流");
          }
          connectedAt = Date.now();
          setStream("已连接");
          setError("");
          await parseSSE(response.body, (event) => {
            if (!alive()) return;
            const data = JSON.parse(event.data);
            if (event.event === "stream.error") {
              if (data.code === "AUTHENTICATION_EXPIRED")
                throw new ApiError(401, data.code, "登录已过期，请重新登录");
              throw new Error("事件流需要重新连接");
            }
            if (event.event === "assistant.delta")
              setDrafts((old) => mergeDelta(old, committed, data));
            if (event.event === "reasoning_summary.delta")
              setSummaries((old) =>
                mergeDelta(old, committed, data).slice(-128),
              );
            if (event.event === "stream.ready") setToolUpdate({ id: cursor });
            if (
              (event.event === "tool.invocation_started" ||
                event.event === "tool.invocation_finished") &&
              event.id &&
              typeof data.run_id === "string"
            )
              setToolUpdate({ runId: data.run_id, id: event.id });
            if (event.event === "message.committed") {
              const message = data.data as Message;
              committed.add(message.id);
              setMessages((old) => mergeMessages(old, [message]));
              setDrafts((old) =>
                old.filter((v) => v.message_id !== message.id),
              );
            }
            if (
              event.event.startsWith("run.") ||
              event.event.includes("failed")
            ) {
              if (
                event.event.includes("failed") ||
                [
                  "run.completed",
                  "run.canceled",
                  "run.needs_attention",
                ].includes(event.event)
              )
                setDrafts((old) => old.filter((v) => v.run_id !== data.run_id));
              scheduleRefresh();
            }
          });
          if (alive()) throw new Error("连接已断开");
        } catch (e) {
          if (!alive()) break;
          setLoading(false);
          if (
            e instanceof ApiError &&
            e.status >= 400 &&
            e.status < 500 &&
            ![408, 429].includes(e.status)
          ) {
            setStream("连接已停止");
            setError(errorText(e));
            break;
          }
          // HTTP 200 alone is not a healthy connection: proxies can accept and
          // immediately close streams. Reset backoff only after a stable stream.
          if (connectedAt !== undefined && Date.now() - connectedAt >= 10_000)
            retry = 0;
          setStream("正在重连");
          if (++retry >= 3)
            setError(`实时连接暂不可用：${errorText(e)}。正在自动重连。`);
          await wait(Math.min(1000 * 2 ** Math.min(retry - 1, 4), 10000));
        }
      }
    })();
    return () => {
      controller.abort();
      clearTimeout(refreshTimer);
    };
  }, [api, id, generation]);
  const addRun = (run: Run) =>
    setRuns((old) => [run, ...old.filter((v) => v.id !== run.id)]);
  return {
    messages,
    transcript,
    runs,
    drafts,
    summaries,
    toolUpdate,
    blocked,
    loading,
    error,
    stream,
    addRun,
    reload: () => reload((v) => v + 1),
  };
}
