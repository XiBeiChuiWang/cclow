import { useEffect, useRef, useState } from "react";
import {
  FilePlus2,
  FlaskConical,
  Paperclip,
  Plus,
  Send,
  Square,
  X,
} from "lucide-react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Api, errorText } from "./api";
import { Empty, Loading, Notice, PageHeading } from "./components";
import { Inspection } from "./Monitor";
import { useConversation } from "./useConversation";
import { useList } from "./useLoad";
import type { Conversation, Resource, Run } from "./types";
const active = (r: Run) =>
  !["succeeded", "failed", "canceled"].includes(r.status);
export function Workbench({ api }: { api: Api }) {
  const agents = useList<Resource>(api, api.projectPath("/agents?limit=100")),
    history = useList<Conversation>(
      api,
      api.projectPath("/conversations?purpose=debug&limit=100"),
    );
  const params = new URLSearchParams(window.location.hash.split("?")[1] || "");
  const [agent, setAgent] = useState(params.get("agent") || ""),
    [id, setId] = useState(params.get("conversation") || ""),
    [text, setText] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [files, setFiles] = useState<Resource[]>([]),
    [selectedRun, setSelectedRun] = useState("");
  const state = useConversation(api, id),
    fileInput = useRef<HTMLInputElement>(null),
    bottom = useRef<HTMLDivElement>(null),
    controller = useRef(new AbortController()),
    conversationRequest = useRef<{ agent: string; key: string } | null>(null),
    pendingRun = useRef<{
      conversation: string;
      fingerprint: string;
      sourceId: string;
      key: string;
    } | null>(null);
  useEffect(() => {
    const c = new AbortController();
    controller.current = c;
    return () => c.abort();
  }, []);
  useEffect(() => {
    const bound = history.items.find((c) => c.id === id);
    if (bound) {
      if (agent !== bound.agent_id) setAgent(bound.agent_id);
    } else if (!id && !agent && agents.items.length)
      setAgent(agents.items[0].id);
  }, [agent, agents.items, history.items, id]);
  useEffect(() => {
    bottom.current?.scrollIntoView?.({ behavior: "smooth", block: "nearest" });
  }, [state.messages, state.drafts]);
  const currentAgent = agents.items.find((a) => a.id === agent),
    running = state.runs.find(active),
    inspected = state.runs.find((r) => r.id === selectedRun) || state.runs[0];
  const ensureConversation = async () => {
    if (id) return id;
    if (!agent) throw new Error("请先创建并选择 Agent");
    if (conversationRequest.current?.agent !== agent)
      conversationRequest.current = { agent, key: crypto.randomUUID() };
    const creation = conversationRequest.current;
    const c = await api.request<Conversation>(
      api.projectPath("/debug/conversations"),
      {
        method: "POST",
        body: { agent_id: agent, title: `${agent} 调试` },
        idempotencyKey: creation.key,
        signal: controller.current.signal,
      },
    );
    conversationRequest.current = null;
    setId(c.id);
    window.history.replaceState(
      null,
      "",
      `#/p/${api.tenantId}/workbench?conversation=${encodeURIComponent(c.id)}`,
    );
    history.refresh();
    return c.id;
  };
  const send = async () => {
    if (!text.trim() && !files.length) return;
    setBusy(true);
    setError("");
    try {
      const conversation = await ensureConversation();
      const fingerprint = JSON.stringify([
        text.trim(),
        files.map((file) => file.id),
      ]);
      if (
        pendingRun.current?.conversation !== conversation ||
        pendingRun.current?.fingerprint !== fingerprint
      )
        pendingRun.current = {
          conversation,
          fingerprint,
          sourceId: crypto.randomUUID(),
          key: crypto.randomUUID(),
        };
      const pending = pendingRun.current;
      const run = await api.request<Run>(
        api.projectPath(`/debug/conversations/${conversation}/runs`),
        {
          method: "POST",
          body: {
            source_request_id: pending.sourceId,
            input: {
              content: [
                ...(text.trim() ? [{ type: "text", text: text.trim() }] : []),
                ...files.map((file) => ({
                  type: "file_ref",
                  file_id: file.id,
                })),
              ],
            },
          },
          idempotencyKey: pending.key,
          signal: controller.current.signal,
        },
      );
      pendingRun.current = null;
      state.addRun(run);
      setSelectedRun(run.id);
      setText("");
      setFiles([]);
    } catch (e) {
      if (!controller.current.signal.aborted) setError(errorText(e));
    } finally {
      if (!controller.current.signal.aborted) setBusy(false);
    }
  };
  const upload = async (file: File) => {
    setBusy(true);
    setError("");
    try {
      const conversation = await ensureConversation(),
        form = new FormData();
      form.append("file", file);
      form.append("conversation_id", conversation);
      const saved = await api.request<Resource>(
        api.projectPath("/debug/files"),
        { method: "POST", body: form, signal: controller.current.signal },
      );
      setFiles((v) => [...v, saved]);
    } catch (e) {
      if (!controller.current.signal.aborted) setError(errorText(e));
    } finally {
      if (!controller.current.signal.aborted) setBusy(false);
    }
  };
  return (
    <>
      <PageHeading
        eyebrow="真实任务验证"
        title="调试工作台"
        description="执行已保存的 Agent 配置。调试上下文独立，CLI 使用所选真实执行环境。"
        action={
          <button
            className="button"
            disabled={busy}
            onClick={() => {
              conversationRequest.current = null;
              pendingRun.current = null;
              setId("");
              window.history.replaceState(
                null,
                "",
                `#/p/${api.tenantId}/workbench`,
              );
              setSelectedRun("");
              setFiles([]);
              setError("");
            }}
          >
            <Plus size={16} />
            新建调试会话
          </button>
        }
      />
      {(error || agents.error || state.error) && (
        <Notice>{error || agents.error || state.error}</Notice>
      )}
      <div className="workbench-controls">
        <label>
          Agent
          <select
            aria-label="调试 Agent"
            disabled={!!id || busy}
            value={agent}
            onChange={(e) => setAgent(e.target.value)}
          >
            <option value="">选择 Agent</option>
            {agents.items.map((a) => (
              <option key={a.id} value={a.id}>
                {a.id}
              </option>
            ))}
          </select>
        </label>
        <label>
          调试会话
          <select
            aria-label="调试会话"
            disabled={busy}
            value={id}
            onChange={(e) => {
              conversationRequest.current = null;
              pendingRun.current = null;
              setId(e.target.value);
              window.history.replaceState(
                null,
                "",
                `#/p/${api.tenantId}/workbench${e.target.value ? `?conversation=${encodeURIComponent(e.target.value)}` : ""}`,
              );
              const conv = history.items.find((c) => c.id === e.target.value);
              if (conv) setAgent(conv.agent_id);
              setFiles([]);
              setSelectedRun("");
            }}
          >
            <option value="">新的独立上下文</option>
            {history.items.map((c) => (
              <option key={c.id} value={c.id}>
                {c.title || c.id} · {c.agent_id}
              </option>
            ))}
            {id && !history.items.some((c) => c.id === id) && (
              <option value={id}>{id}</option>
            )}
          </select>
        </label>
        <div className="workbench-meta">
          <span className="status-pill">
            {currentAgent?.environment_id
              ? `环境 · ${String(currentAgent.environment_id)}`
              : "模型 / 项目默认环境"}
          </span>
          <span className="stream-state">
            <i />
            {state.stream || "等待连接"}
          </span>
        </div>
      </div>
      <div className="workbench-grid">
        <section className="panel debug-chat">
          <header>
            <FlaskConical size={17} />
            <strong>与 Agent 对话</strong>
            <small>{id ? "管理专用上下文" : "选择 Agent 后即可开始"}</small>
          </header>
          <div className="debug-messages">
            {state.loading ? (
              <Loading />
            ) : !state.messages.length && !state.drafts.length ? (
              <Empty
                icon={<FlaskConical size={28} />}
                title="先在这里验证一次任务"
              >
                <p>发送问题、上传文件，观察模型与工具如何完成工作。</p>
                <div className="suggestion-row">
                  {[
                    "介绍你的能力和可使用的工具",
                    "检索项目知识，整理一份要点摘要",
                  ].map((prompt) => (
                    <button key={prompt} onClick={() => setText(prompt)}>
                      {prompt}
                    </button>
                  ))}
                </div>
              </Empty>
            ) : null}
            {state.messages
              .filter((m) => m.role === "user" || m.role === "assistant")
              .map((message) => (
                <article
                  className={`debug-message ${message.role}`}
                  key={message.id}
                >
                  <span>{message.role === "user" ? "你" : "Agent"}</span>
                  <div className="markdown">
                    {message.content.map((block, index) =>
                      block.type === "text" ? (
                        <ReactMarkdown key={index} remarkPlugins={[remarkGfm]}>
                          {block.text || ""}
                        </ReactMarkdown>
                      ) : block.type === "file_ref" ? (
                        <small key={index}>附件 · {block.file_id}</small>
                      ) : null,
                    )}
                  </div>
                </article>
              ))}
            {state.drafts.map((d) => (
              <article
                className="debug-message assistant streaming"
                key={d.message_id}
              >
                <span>Agent · 生成中</span>
                <div className="markdown">
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>
                    {d.text || "正在思考…"}
                  </ReactMarkdown>
                </div>
              </article>
            ))}
            {running && !state.drafts.some((d) => d.run_id === running.id) && (
              <p className="muted-text" role="status">
                {running.status === "queued"
                  ? "等待执行…"
                  : running.status === "running"
                    ? "Agent 正在处理，可在右侧查看进度。"
                    : ""}
              </p>
            )}
            {state.runs.find((r) => r.status === "failed")?.error && (
              <Notice>
                {state.runs.find((r) => r.status === "failed")!.error!.message}
              </Notice>
            )}
            <div ref={bottom} />
          </div>
          <form
            className="debug-composer"
            onSubmit={(e) => {
              e.preventDefault();
              void send();
            }}
          >
            {state.blocked && (
              <Notice>当前任务需要处置，请在右侧运行检查器查看详情。</Notice>
            )}
            {files.length > 0 && (
              <div className="attachment-list">
                {files.map((file) => (
                  <span key={file.id}>
                    <FilePlus2 size={14} />
                    {String(file.filename)}
                    <button
                      type="button"
                      aria-label={`移除 ${String(file.filename)}`}
                      onClick={async () => {
                        try {
                          await api.request(
                            api.projectPath(`/debug/files/${file.id}`),
                            { method: "DELETE" },
                          );
                          setFiles((v) => v.filter((f) => f.id !== file.id));
                        } catch (e) {
                          setError(errorText(e));
                        }
                      }}
                    >
                      <X size={13} />
                    </button>
                  </span>
                ))}
              </div>
            )}
            <textarea
              aria-label="调试输入"
              rows={3}
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder="输入任务，Enter 换行，点击发送开始执行…"
              disabled={busy || !agent}
            />
            <div className="composer-actions">
              <input
                hidden
                ref={fileInput}
                type="file"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) void upload(file);
                  e.target.value = "";
                }}
              />
              <button
                className="text-button"
                type="button"
                disabled={busy || !agent}
                onClick={() => fileInput.current?.click()}
              >
                <Paperclip size={16} />
                上传附件
              </button>
              {running ? (
                <button
                  className="button"
                  type="button"
                  onClick={async () => {
                    try {
                      state.addRun(
                        await api.request<Run>(
                          api.projectPath(`/runs/${running.id}/cancellations`),
                          { method: "POST", body: {} },
                        ),
                      );
                    } catch (e) {
                      setError(errorText(e));
                    }
                  }}
                >
                  <Square size={14} />
                  停止任务
                </button>
              ) : (
                <button
                  className="button primary"
                  disabled={
                    busy ||
                    !agent ||
                    (!text.trim() && !files.length) ||
                    state.blocked
                  }
                >
                  <Send size={15} />
                  {busy ? "提交中…" : "发送"}
                </button>
              )}
            </div>
          </form>
        </section>
        <section className="panel debug-inspector">
          <header>
            <h3>运行检查器</h3>
            <small>实际调用与执行记录</small>
          </header>
          {state.runs.length > 0 && (
            <select
              aria-label="查看运行"
              value={inspected?.id || ""}
              onChange={(e) => setSelectedRun(e.target.value)}
            >
              {state.runs.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.id} · {r.status}
                </option>
              ))}
            </select>
          )}
          {inspected ? (
            <Inspection
              api={api}
              run={inspected}
              summaries={state.summaries.filter(
                (summary) => summary.run_id === inspected.id,
              )}
              onChanged={state.reload}
            />
          ) : (
            <Empty title="等待一次运行">
              提交后查看模型调用、工具执行、日志和产物。
            </Empty>
          )}
        </section>
      </div>
    </>
  );
}
