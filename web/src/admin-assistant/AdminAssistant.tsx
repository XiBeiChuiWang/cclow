import { useEffect, useRef, useState, type FormEvent } from "react";
import { ExternalLink, MessageSquarePlus, Send, Square } from "lucide-react";
import ReactMarkdown, { defaultUrlTransform } from "react-markdown";
import remarkGfm from "remark-gfm";
import { errorText, type Api } from "../api";
import { Empty, Loading, Notice, PageHeading } from "../components";
import { useList } from "../useLoad";
import {
  maxMessageBytes,
  messageBytes,
  streamAssistantTurn,
  type AssistantActivity,
  type AssistantMessage,
} from "./stream";
import "./assistant.css";

type ModelProfile = { id: string; model_id?: string; disabled?: boolean };
type TranscriptItem = { key: string; turn: number } & (
  | { type: "message"; message: AssistantMessage }
  | { type: "activity"; activity: AssistantActivity; interrupted?: boolean }
  | { type: "error"; text: string }
);

const authPath = "/connect/v1/sessions/";

function authorizationURL(value?: string) {
  if (!value) return;
  try {
    const url = new URL(value);
    const loopback = ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname);
    if (url.protocol !== "https:" && !(url.protocol === "http:" && loopback))
      return;
    if (url.username || url.password || url.hash) return;
    if (
      !url.pathname.startsWith(authPath) ||
      !/^[\w-]+$/.test(url.pathname.slice(authPath.length))
    )
      return;
    if (!/^\?token=[\w-]+$/.test(url.search)) return;
    return url.href;
  } catch {
    return;
  }
}

function markdownURL(value: string) {
  try {
    const url = new URL(value, window.location.href);
    if (decodeURIComponent(url.pathname).startsWith(authPath)) return;
  } catch {
    return;
  }
  return defaultUrlTransform(value) || undefined;
}

function TranscriptEntry({ item }: { item: TranscriptItem }) {
  if (item.type === "error") return <Notice>{item.text}</Notice>;
  if (item.type === "message") {
    const { role, content } = item.message;
    return (
      <article className={`debug-message ${role}`}>
        <span>{role === "user" ? "你" : "配置助手"}</span>
        <div className="markdown">
          <ReactMarkdown remarkPlugins={[remarkGfm]} urlTransform={markdownURL}>
            {content}
          </ReactMarkdown>
        </div>
      </article>
    );
  }
  const { status, message, job_id, url } = item.activity;
  const link = authorizationURL(url);
  return (
    <article className="assistant-activity">
      <div>
        <span
          className="assistant-activity-state"
          data-state={item.interrupted ? "interrupted" : status}
        >
          {item.interrupted
            ? "结果待确认"
            : { running: "执行中", succeeded: "已完成", failed: "执行失败" }[
                status
              ]}
        </span>
        <strong>{item.activity.name}</strong>
        <span>{message}</span>
        {job_id && <code className="muted-text">{job_id}</code>}
      </div>
      {link && (
        <a
          className="assistant-auth-link"
          href={link}
          target="_blank"
          rel="noopener noreferrer"
        >
          打开授权页面 <ExternalLink size={14} aria-hidden="true" />
        </a>
      )}
    </article>
  );
}

export function AdminAssistant({ api }: { api: Api }) {
  const models = useList<ModelProfile>(
    api,
    "/admin/v1/model-profiles?limit=100",
  );
  const enabled = models.items.filter((model) => !model.disabled);
  const [selected, setSelected] = useState("");
  const modelId = enabled.some((model) => model.id === selected)
    ? selected
    : enabled[0]?.id || "";
  const [draft, setDraft] = useState("");
  const [transcript, setTranscript] = useState<TranscriptItem[]>([]);
  const [phase, setPhase] = useState<"connecting" | "working" | null>(null);
  const [status, setStatus] = useState("");
  const request = useRef<AbortController | null>(null);
  const turnCounter = useRef(0);
  const viewport = useRef<HTMLDivElement>(null);
  const followTail = useRef(true);
  const content = draft.trim();
  const tooLarge = messageBytes(content) > maxMessageBytes;

  useEffect(
    () => () => {
      request.current?.abort();
      request.current = null;
    },
    [api],
  );

  useEffect(() => {
    const node = viewport.current;
    if (node && followTail.current) node.scrollTop = node.scrollHeight;
  }, [transcript]);

  async function send(event: FormEvent) {
    event.preventDefault();
    if (request.current || !modelId || !content || tooLarge) return;

    const turn = ++turnCounter.current;
    const controller = new AbortController();
    request.current = controller;
    const latest: AssistantMessage = { role: "user", content };
    const history = transcript.flatMap((item) =>
      item.type === "message" ? [item.message] : [],
    );
    followTail.current = true;
    setDraft("");
    setStatus("");
    setPhase("connecting");
    setTranscript((items) => [
      ...items,
      { key: `${turn}:user`, turn, type: "message", message: latest },
    ]);

    const record = (item: TranscriptItem) =>
      setTranscript((items) => {
        const position = items.findIndex(
          (previous) => previous.key === item.key,
        );
        if (position < 0) return [...items, item];
        const previous = items[position];
        if (item.type === "activity" && previous.type === "activity") {
          item = {
            ...item,
            activity: {
              ...item.activity,
              job_id: item.activity.job_id ?? previous.activity.job_id,
              url: item.activity.url ?? previous.activity.url,
            },
          };
        }
        return items.map((entry, index) => (index === position ? item : entry));
      });

    try {
      await streamAssistantTurn(
        api,
        modelId,
        [...history, latest],
        controller.signal,
        (event) => {
          if (event.type === "ready") setPhase("working");
          if (event.type === "text")
            record({
              key: `${turn}:text:${event.id}`,
              turn,
              type: "message",
              message: { role: "assistant", content: event.text },
            });
          if (event.type === "activity")
            record({
              key: `${turn}:activity:${event.activity.id}`,
              turn,
              type: "activity",
              activity: event.activity,
            });
        },
      );
    } catch (error) {
      if (request.current !== controller) return;
      setTranscript((items) =>
        items.map((item) =>
          item.turn === turn &&
          item.type === "activity" &&
          item.activity.status === "running"
            ? { ...item, interrupted: true }
            : item,
        ),
      );
      if (controller.signal.aborted)
        setStatus("已停止接收回复。已提交的管理任务可能仍在执行。");
      else
        record({
          key: `${turn}:error`,
          turn,
          type: "error",
          text: errorText(error),
        });
    } finally {
      if (request.current === controller) {
        request.current = null;
        setPhase(null);
      }
    }
  }

  return (
    <>
      <PageHeading
        eyebrow="工作空间"
        title="配置助手"
        description="通过对话导入公共 Skills、安装公共 CLI，并配置项目 Agent。"
        action={
          <button
            className="button"
            disabled={!!phase || (!transcript.length && !draft)}
            onClick={() => {
              setTranscript([]);
              setDraft("");
              setStatus("");
            }}
          >
            <MessageSquarePlus size={16} /> 新对话
          </button>
        }
      />
      <section
        aria-label="配置对话"
        className="panel debug-chat assistant-chat"
      >
        <header className="assistant-toolbar">
          <label className="field">
            <span className="field-label">公共模型</span>
            <select
              value={modelId}
              onChange={(event) => setSelected(event.target.value)}
              disabled={!enabled.length}
            >
              {!enabled.length && (
                <option value="">
                  {models.loading ? "正在加载…" : "暂无可用模型"}
                </option>
              )}
              {enabled.map((model) => (
                <option key={model.id} value={model.id}>
                  {model.id}
                  {model.model_id && model.model_id !== model.id
                    ? ` · ${model.model_id}`
                    : ""}
                </option>
              ))}
            </select>
          </label>
          <span className="muted-text" role="status">
            {phase === "connecting"
              ? "正在连接…"
              : phase === "working"
                ? "正在处理…"
                : ""}
          </span>
        </header>
        <div
          className="debug-messages assistant-transcript"
          role="log"
          aria-label="对话内容"
          ref={viewport}
          onScroll={({ currentTarget: node }) => {
            followTail.current =
              node.scrollHeight - node.clientHeight - node.scrollTop < 60;
          }}
        >
          {models.loading && <Loading />}
          {models.error && <Notice>{models.error}</Notice>}
          {!models.loading && !models.error && !enabled.length && (
            <Empty
              title="暂无可用的公共模型"
              action={
                <a href="#/models" className="button">
                  配置公共模型
                </a>
              }
            />
          )}
          {!transcript.length && enabled.length > 0 && (
            <Empty title="要配置什么？">
              告诉助手要操作的项目、Skill 仓库或 CLI 名称。
            </Empty>
          )}
          {transcript.map((item) => (
            <TranscriptEntry key={item.key} item={item} />
          ))}
          {status && (
            <p className="muted-text" role="status">
              {status}
            </p>
          )}
        </div>
        <form className="debug-composer assistant-composer" onSubmit={send}>
          {tooLarge && <Notice>单条消息最多 12 KiB，请缩短后再发送。</Notice>}
          <textarea
            aria-label="配置助手输入"
            aria-invalid={tooLarge}
            rows={3}
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            placeholder="输入配置需求…"
          />
          <div className="composer-actions">
            {phase ? (
              <button
                className="button"
                type="button"
                onClick={() => request.current?.abort()}
              >
                <Square size={14} /> 停止回复
              </button>
            ) : (
              <button
                className="button primary"
                disabled={!modelId || !content || tooLarge}
              >
                <Send size={15} /> 发送
              </button>
            )}
          </div>
        </form>
      </section>
    </>
  );
}
