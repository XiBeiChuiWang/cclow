import { useEffect, useRef, useState } from "react";
import {
  Bot,
  Cable,
  Check,
  Copy,
  FileText,
  MessageSquare,
  Plus,
  Search,
  Send,
  Sparkles,
  Square,
  Terminal,
  RefreshCw,
} from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Api, errorText } from "./api";
import { Empty, Loading, Logo, Notice, Status } from "./components";
import { useConversation } from "./useConversation";
import type { Agent, Conversation, Message, Run } from "./types";

const active = (run: Run) =>
  ["queued", "running", "waiting_tool", "canceling"].includes(run.status);
function MessageView({ message }: { message: Message }) {
  const [copied, setCopied] = useState(false);
  const text = message.content
    .filter((v) => v.type === "text")
    .map((v) => v.text || "")
    .join("\n");
  if (message.role === "tool")
    return (
      <details className="tool-message">
        <summary>
          <Terminal size={15} />
          工具执行结果
        </summary>
        <pre>{text}</pre>
      </details>
    );
  return (
    <article className={`message message-${message.role}`}>
      <div className="message-avatar">
        {message.role === "user" ? "你" : <Logo small />}
      </div>
      <div className="message-body">
        <div className="message-author">
          {message.role === "user" ? "你" : "Agent"}
          <time>
            {new Date(message.created_at).toLocaleTimeString("zh-CN", {
              hour: "2-digit",
              minute: "2-digit",
            })}
          </time>
        </div>
        {text && (
          <div className="markdown">
            <Markdown remarkPlugins={[remarkGfm]}>{text}</Markdown>
          </div>
        )}
        {message.content
          .filter((v) => v.type === "file_ref")
          .map((v) => (
            <span className="file-ref" key={v.file_id}>
              <FileText size={15} />
              {v.file_id}
            </span>
          ))}
        {message.tool_calls?.map((call) => (
          <details key={call.id} className="tool-message">
            <summary>
              <Terminal size={15} />
              {call.name}
            </summary>
            <pre>{call.arguments}</pre>
          </details>
        ))}
        {text && message.role !== "user" && (
          <button
            className="icon-button copy-message"
            aria-label="复制回答"
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(text);
                setCopied(true);
                setTimeout(() => setCopied(false), 2000);
              } catch {
                setCopied(false);
              }
            }}
          >
            {copied ? <Check size={15} /> : <Copy size={15} />}
          </button>
        )}
      </div>
    </article>
  );
}
export function Chat({ api, onConnect }: { api: Api; onConnect: () => void }) {
  const connected = !!(api.connection.appKey || api.connection.configKey);
  const [conversations, setConversations] = useState<Conversation[]>([]),
    [agents, setAgents] = useState<Agent[]>([]);
  const [id, setId] = useState(""),
    [agentId, setAgentId] = useState(""),
    [bindingId, setBindingId] = useState("");
  const [search, setSearch] = useState(""),
    [text, setText] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(connected),
    [listVersion, refreshList] = useState(0);
  const pending = useRef<{
    text: string;
    key: string;
    source: string;
    conversation?: Conversation;
    agentId: string;
    bindingId: string;
  } | null>(null);
  const controllerRef = useRef(new AbortController());
  const data = useConversation(api, id);
  const selectedId = useRef(id);
  selectedId.current = id;
  const bottom = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const controller = new AbortController();
    controllerRef.current = controller;
    return () => controller.abort();
  }, [api]);
  useEffect(() => {
    if (!connected) return;
    const controller = new AbortController();
    setLoading(true);
    void Promise.all([
      api.all<Conversation>(
        "/v1/conversations?limit=100&status=active",
        controller.signal,
      ),
      api.all<Agent>("/v1/catalog/agents?limit=100", controller.signal),
    ])
      .then(([items, catalog]) => {
        if (controller.signal.aborted) return;
        setConversations(items);
        setAgents(catalog);
        setAgentId((old) => old || catalog[0]?.id || "");
        setBindingId((old) => old || catalog[0]?.binding_ids[0] || "");
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(errorText(e));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [api, connected, listVersion]);
  useEffect(() => {
    bottom.current?.scrollIntoView?.({ block: "end", behavior: "smooth" });
  }, [data.messages.length, data.drafts, data.runs.length]);
  const selected = conversations.find((v) => v.id === id);
  const choose = (conversation: Conversation) => {
    setId(conversation.id);
    setAgentId(conversation.agent_id);
    setBindingId(conversation.binding_id);
    setError("");
    pending.current = null;
  };
  const newChat = () => {
    setId("");
    setText("");
    setError("");
    pending.current = null;
  };
  const send = async () => {
    if (!text.trim() || busy || !agentId || !bindingId) return;
    setBusy(true);
    setError("");
    const signal = controllerRef.current.signal;
    if (
      !pending.current ||
      pending.current.text !== text ||
      pending.current.agentId !== agentId ||
      pending.current.bindingId !== bindingId
    )
      pending.current = {
        text,
        key: crypto.randomUUID(),
        source: crypto.randomUUID(),
        agentId,
        bindingId,
      };
    const action = pending.current;
    try {
      let conversation = action.conversation || selected;
      if (!conversation) {
        conversation = await api.request<Conversation>("/v1/conversations", {
          method: "POST",
          signal,
          idempotencyKey: `conv-${action.key}`,
          body: {
            binding_id: bindingId,
            agent_id: agentId,
            title: text.trim().slice(0, 60),
          },
        });
        if (signal.aborted) return;
        action.conversation = conversation;
        setConversations((old) => [
          conversation!,
          ...old.filter((v) => v.id !== conversation!.id),
        ]);
        setId(conversation.id);
      }
      const run = await api.request<Run>(
        `/v1/conversations/${conversation.id}/runs`,
        {
          method: "POST",
          signal,
          idempotencyKey: action.key,
          body: {
            source_request_id: action.source,
            input: { content: [{ type: "text", text: action.text }] },
          },
        },
      );
      if (signal.aborted) return;
      data.addRun(run);
      setText("");
      pending.current = null;
      refreshList((v) => v + 1);
    } catch (e) {
      if (!signal.aborted) setError(errorText(e));
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  };
  const cancel = async (run: Run) => {
    const conversationAtStart = id;
    const signal = controllerRef.current.signal;
    const current = () =>
      !signal.aborted && selectedId.current === conversationAtStart;
    try {
      await api.request(`/v1/runs/${run.id}/cancellations`, {
        method: "POST",
        body: {},
        signal,
      });
      if (current())
        data.addRun({ ...run, status: "canceling", cancel_requested: true });
    } catch (e) {
      if (current()) setError(errorText(e));
    }
  };
  if (!connected)
    return (
      <div className="chat-unconnected">
        <Empty
          icon={<Cable size={28} />}
          title="连接你的 Agent 工作空间"
          action={
            <button className="button primary" onClick={onConnect}>
              连接 Agent 服务
            </button>
          }
        >
          填写应用 Key 或配置 Key，即可开始对话。
        </Empty>
      </div>
    );
  return (
    <div className="chat-layout">
      <aside className="conversation-panel">
        <div className="conversation-title">
          <span>对话</span>
          <button
            className="icon-button"
            aria-label="刷新会话"
            onClick={() => refreshList((v) => v + 1)}
          >
            <RefreshCw size={16} />
          </button>
        </div>
        <button className="button new-chat" disabled={busy} onClick={newChat}>
          <Plus size={17} />
          新建对话
        </button>
        <div className="search-box">
          <Search size={15} />
          <input
            aria-label="搜索对话"
            placeholder="搜索对话"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
        <div className="conversation-list">
          {loading ? (
            <Loading />
          ) : (
            conversations
              .filter((v) =>
                (v.title || v.id).toLowerCase().includes(search.toLowerCase()),
              )
              .map((v) => (
                <button
                  key={v.id}
                  className={`conversation-item ${id === v.id ? "selected" : ""}`}
                  disabled={busy}
                  onClick={() => choose(v)}
                >
                  <MessageSquare size={16} />
                  <span>
                    {v.title || "未命名对话"}
                    <small>{v.agent_id}</small>
                  </span>
                </button>
              ))
          )}
          {!loading && !conversations.length && (
            <p className="muted conversation-empty">你的对话将显示在这里</p>
          )}
        </div>
        <div className="conversation-note">
          <Sparkles size={15} />
          <span>每段对话，持续积累上下文</span>
        </div>
      </aside>
      <section className="chat-main">
        <header className="chat-toolbar">
          <div>
            <Bot size={18} />
            <strong>{selected?.title || "新的对话"}</strong>
            {id && data.stream && (
              <span className="stream-label">{data.stream}</span>
            )}
          </div>
          <div className="agent-selectors">
            <select
              aria-label="选择 Agent"
              value={agentId}
              disabled={!!id || busy}
              onChange={(e) => {
                setAgentId(e.target.value);
                setBindingId(
                  agents.find((v) => v.id === e.target.value)?.binding_ids[0] ||
                    "",
                );
              }}
            >
              {!agents.length && <option value="">暂无 Agent</option>}
              {agents.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.id}
                </option>
              ))}
            </select>
            <select
              aria-label="选择接入渠道"
              value={bindingId}
              disabled={!!id || busy}
              onChange={(e) => setBindingId(e.target.value)}
            >
              {agents
                .find((v) => v.id === agentId)
                ?.binding_ids.map((v) => (
                  <option key={v} value={v}>
                    {v}
                  </option>
                ))}
            </select>
          </div>
        </header>
        <div className="chat-scroll">
          {data.loading ? (
            <Loading />
          ) : (
            !id && (
              <div className="chat-welcome">
                <div className="welcome-mark">
                  <Logo />
                </div>
                <div className="eyebrow">YOUR AGENT WORKSPACE</div>
                <h1>你好，今天想完成什么？</h1>
                <p>
                  从一个问题开始，让 Agent 帮你找到答案、连接工具、完成工作。
                </p>
                <div className="suggestions">
                  {[
                    [
                      <FileText size={20} />,
                      "整理一份方案",
                      "帮我把想法整理成一份清晰、可执行的方案",
                    ],
                    [
                      <Search size={20} />,
                      "检索知识与资料",
                      "帮我检索相关知识，并标注答案的来源",
                    ],
                    [
                      <Terminal size={20} />,
                      "处理一个复杂任务",
                      "帮我拆解这个任务，并用合适的工具完成它",
                    ],
                  ].map(([icon, title, prompt]) => (
                    <button
                      key={String(title)}
                      onClick={() => setText(String(prompt))}
                    >
                      <span>{icon}</span>
                      <strong>{title}</strong>
                      <small>开始一个新的思路</small>
                    </button>
                  ))}
                </div>
              </div>
            )
          )}
          <div className="messages">
            {data.messages.map((message) => (
              <MessageView key={message.id} message={message} />
            ))}
            {data.runs
              .filter(
                (run) =>
                  active(run) &&
                  !data.messages.some(
                    (m) => m.run_id === run.id && m.role === "user",
                  ),
              )
              .map((run) => (
                <div className="pending-input" key={run.id}>
                  {run.input.content.map((v) => v.text).join("\n")}
                </div>
              ))}
            {data.drafts.map((draft) => (
              <article className="message" key={draft.message_id}>
                <div className="message-avatar">
                  <Logo small />
                </div>
                <div className="message-body markdown streaming">
                  {draft.incomplete ? (
                    <p className="muted">实时连接中断过，正在等待完整回答…</p>
                  ) : (
                    <Markdown remarkPlugins={[remarkGfm]}>
                      {draft.text}
                    </Markdown>
                  )}
                </div>
              </article>
            ))}
            {data.runs
              .filter((run) =>
                ["failed", "needs_attention"].includes(run.status),
              )
              .map((run) => (
                <Notice key={run.id}>
                  {run.status === "needs_attention"
                    ? "任务需要人工处置，请在后台核对执行状态。"
                    : "任务执行失败。"}{" "}
                  {run.error?.message}
                </Notice>
              ))}
            {data.blocked && (
              <Notice>
                此会话当前被阻塞，需要先处理不确定的工具执行结果。
              </Notice>
            )}
            <div ref={bottom} />
          </div>
        </div>
        <div className="composer-area">
          {(error || data.error) && <Notice>{error || data.error}</Notice>}
          {data.runs.filter(active).map((run) => (
            <div className="run-status" key={run.id}>
              <div>
                <span className="pulse" />
                <Status value={run.status} />
                {run.cancel_requested && <span>正在停止…</span>}
              </div>
              <button
                className="text-button"
                disabled={run.cancel_requested || run.status === "canceling"}
                onClick={() => cancel(run)}
              >
                <Square size={13} />
                停止任务
              </button>
            </div>
          ))}
          <form
            className="composer"
            onSubmit={(e) => {
              e.preventDefault();
              void send();
            }}
          >
            <textarea
              aria-label="消息"
              rows={2}
              placeholder="向 Agent 发送消息…"
              value={text}
              disabled={busy}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (
                  e.key === "Enter" &&
                  !e.shiftKey &&
                  !e.nativeEvent.isComposing
                ) {
                  e.preventDefault();
                  void send();
                }
              }}
            />
            <div className="composer-bottom">
              <span>
                <Sparkles size={14} />
                由你的 Agent 驱动
              </span>
              <button
                className="send-button"
                aria-label="发送消息"
                disabled={
                  !text.trim() || busy || !agentId || !bindingId || data.blocked
                }
              >
                <Send size={18} />
              </button>
            </div>
          </form>
          <p className="composer-hint">
            Enter 发送，Shift + Enter 换行 · AI 的回答可能有误，请核实重要信息
          </p>
        </div>
      </section>
    </div>
  );
}
