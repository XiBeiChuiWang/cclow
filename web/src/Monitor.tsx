import { useEffect, useState } from "react";
import { Activity, Download, RefreshCw, Square } from "lucide-react";
import ReactMarkdown from "react-markdown";
import { Api, errorText } from "./api";
import { Empty, Loading, Modal, Notice, PageHeading } from "./components";
import { useList } from "./useLoad";
import { useConversation } from "./useConversation";
import type { Resource, Run } from "./types";
export function Monitor({ api }: { api: Api }) {
  const [tab, setTab] = useState("runs"),
    [purpose, setPurpose] = useState(""),
    [selected, setSelected] = useState<Resource | null>(null),
    [error, setError] = useState(""),
    [notice, setNotice] = useState("");
  const data = useList<Resource>(
    api,
    api.projectPath(
      `/${tab}?limit=100${purpose && ["runs", "conversations"].includes(tab) ? `&purpose=${purpose}` : ""}`,
    ),
  );
  return (
    <>
      <PageHeading
        eyebrow="运行观测"
        title="运行记录"
        description="查看线上与调试任务，保留真实执行状态。"
        action={
          <button className="button" onClick={data.refresh}>
            <RefreshCw size={15} />
            刷新
          </button>
        }
      />
      <div className="monitor-filters">
        <div className="tabs">
          {[
            ["runs", "任务"],
            ["conversations", "会话"],
            ["operations", "异步操作"],
            ["deliveries", "结果投递"],
          ].map(([id, label]) => (
            <button
              className={tab === id ? "active" : ""}
              key={id}
              onClick={() => {
                setTab(id);
                setSelected(null);
              }}
            >
              {label}
            </button>
          ))}
        </div>
        {["runs", "conversations"].includes(tab) && (
          <select
            aria-label="运行来源"
            value={purpose}
            onChange={(e) => setPurpose(e.target.value)}
          >
            <option value="">线上与调试</option>
            <option value="business">线上业务</option>
            <option value="debug">管理调试</option>
          </select>
        )}
      </div>
      {(error || data.error) && <Notice>{error || data.error}</Notice>}
      {notice && <Notice success>{notice}</Notice>}
      <section className="panel">
        {data.loading ? (
          <Loading />
        ) : !data.items.length ? (
          <Empty icon={<Activity size={25} />} title="暂无运行记录" />
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>标识</th>
                  <th>Agent / 类型</th>
                  <th>状态</th>
                  <th>时间</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((item) => (
                  <tr key={item.id}>
                    <td>
                      <button
                        className="text-button"
                        onClick={() => setSelected(item)}
                      >
                        {String(item.title || item.id)}
                      </button>
                      <small>
                        {String(
                          item.trigger_type ||
                            item.purpose ||
                            item.conversation_id ||
                            "",
                        )}
                      </small>
                    </td>
                    <td>
                      {String(
                        item.agent_id || item.kind || item.endpoint_id || "—",
                      )}
                    </td>
                    <td>
                      <span
                        className={`status-pill ${item.status === "failed" ? "failed" : ""}`}
                      >
                        {String(item.status)}
                      </span>
                    </td>
                    <td>
                      {new Date(
                        String(item.created_at || item.updated_at),
                      ).toLocaleString()}
                    </td>
                    <td>
                      <button
                        className="text-button"
                        onClick={() => setSelected(item)}
                      >
                        详情
                      </button>
                      {tab === "runs" &&
                        !["succeeded", "failed", "canceled"].includes(
                          String(item.status),
                        ) && (
                          <button
                            className="text-button danger"
                            onClick={async () => {
                              try {
                                await api.request(
                                  api.projectPath(
                                    `/runs/${item.id}/cancellations`,
                                  ),
                                  { method: "POST", body: {} },
                                );
                                data.refresh();
                              } catch (e) {
                                setError(errorText(e));
                              }
                            }}
                          >
                            取消
                          </button>
                        )}
                      {tab === "deliveries" && (
                        <button
                          className="text-button"
                          onClick={async () => {
                            try {
                              await api.request(
                                api.projectPath(
                                  `/deliveries/${item.id}/redeliveries`,
                                ),
                                { method: "POST", body: {} },
                              );
                              setNotice("已登记重新投递，请查看投递尝试记录。");
                              data.refresh();
                            } catch (e) {
                              setError(errorText(e));
                            }
                          }}
                        >
                          重投
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      {selected && (
        <Modal
          wide
          title={
            tab === "runs"
              ? "运行详情"
              : tab === "conversations"
                ? "会话观测"
                : "记录详情"
          }
          subtitle={selected.id}
          onClose={() => setSelected(null)}
        >
          <div className="modal-body">
            {tab === "runs" ? (
              <Inspection
                api={api}
                run={selected as unknown as Run}
                onChanged={() => {
                  data.refresh();
                  setSelected(null);
                }}
              />
            ) : tab === "conversations" ? (
              <ConversationObservation api={api} id={selected.id} />
            ) : (
              <pre className="code-block">
                {JSON.stringify(selected, null, 2)}
              </pre>
            )}
          </div>
        </Modal>
      )}
    </>
  );
}
function ConversationObservation({ api, id }: { api: Api; id: string }) {
  const state = useConversation(api, id);
  return (
    <>
      {state.error && <Notice>{state.error}</Notice>}
      <div className="read-only-label">只读观测 · {state.stream}</div>
      {state.loading ? (
        <Loading />
      ) : (
        state.messages
          .filter((m) => ["user", "assistant"].includes(m.role))
          .map((m) => (
            <article className={`debug-message ${m.role}`} key={m.id}>
              <span>{m.role}</span>
              <ReactMarkdown>
                {m.content
                  .filter((c) => c.type === "text")
                  .map((c) => c.text)
                  .join("\n")}
              </ReactMarkdown>
            </article>
          ))
      )}
    </>
  );
}
export function Inspection({
  api,
  run,
  onChanged,
  summaries = [],
}: {
  api: Api;
  run: Run;
  summaries?: { attempt_id: string; text: string; incomplete?: boolean }[];
  onChanged?: () => void;
}) {
  const [models, setModels] = useState<Resource[]>([]),
    [tools, setTools] = useState<Resource[]>([]),
    [artifacts, setArtifacts] = useState<Resource[]>([]),
    [error, setError] = useState(""),
    [logs, setLogs] = useState<Record<string, unknown>>({}),
    [refresh, setRefresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = async () => {
      try {
        const [m, t, a] = await Promise.all([
          api.all<Resource>(
            api.projectPath(`/runs/${run.id}/model-attempts?limit=100`),
            controller.signal,
          ),
          api.all<Resource>(
            api.projectPath(`/runs/${run.id}/tool-invocations?limit=100`),
            controller.signal,
          ),
          api.all<Resource>(
            api.projectPath(`/artifacts?run_id=${run.id}&limit=100`),
            controller.signal,
          ),
        ]);
        if (!controller.signal.aborted) {
          setModels(m);
          setTools(t);
          setArtifacts(a);
          if (!["succeeded", "failed", "canceled"].includes(run.status))
            timer = setTimeout(load, 1500);
        }
      } catch (e) {
        if (!controller.signal.aborted) setError(errorText(e));
      }
    };
    setModels([]);
    setTools([]);
    setArtifacts([]);
    setLogs({});
    setError("");
    void load();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [api, run.id, run.status, refresh]);
  const resolve = async () => {
    if (!tools.some((t) => t.confirmation === "uncertain")) {
      setError("尚未找到结果不明的工具记录，请刷新运行检查器后重试。");
      return;
    }
    if (
      !window.confirm(
        "确认已在外部核实命令没有执行，再允许重新运行？此操作可能产生业务副作用。",
      )
    )
      return;
    try {
      await api.request(api.projectPath(`/runs/${run.id}/resolutions`), {
        method: "POST",
        body: {
          action: "authorize_retry",
          invocation_id: tools.find((t) => t.confirmation === "uncertain")?.id,
          reason: "管理员已核实外部执行结果，授权一次重试",
        },
      });
      onChanged?.();
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <div className="inspection-body">
      <div className="run-status-line">
        <span
          className={`status-pill ${run.status === "failed" ? "failed" : ""}`}
        >
          {run.status}
        </span>
        <button
          className="icon-button"
          aria-label="刷新运行检查"
          onClick={() => setRefresh((v) => v + 1)}
        >
          <RefreshCw size={15} />
        </button>
      </div>
      <code className="run-id">{run.id}</code>
      {run.error && <Notice>{run.error.message || run.error.code}</Notice>}
      {error && <Notice>{error}</Notice>}
      <dl className="run-facts">
        <div>
          <dt>触发来源</dt>
          <dd>{String(run.trigger_type || "—")}</dd>
        </div>
        <div>
          <dt>配置快照</dt>
          <dd>
            <code>
              {String(
                (run as unknown as Resource).config_revision || "—",
              ).slice(0, 16)}
            </code>
          </dd>
        </div>
        <div>
          <dt>Token 用量</dt>
          <dd>{run.usage?.total_tokens || 0}</dd>
        </div>
      </dl>
      {run.status === "needs_attention" && (
        <div className="setup-note">
          <p>外部执行结果不明，任务已暂停。核实 CLI 的实际结果后再进行处置。</p>
          <button className="button" onClick={resolve}>
            核实后处置
          </button>
        </div>
      )}
      {run.trigger_type === "debug" && (
        <>
          <h4>推理摘要</h4>
          {models
            .filter((m) => m.reasoning_summary)
            .map((model) => (
              <details
                className="trace-item"
                key={model.id}
                open={
                  summaries.some((s) => s.attempt_id === model.id) || undefined
                }
              >
                <summary>模型调用 {String(model.attempt_number)}</summary>
                <p style={{ whiteSpace: "pre-wrap" }}>
                  {String(model.reasoning_summary)}
                </p>
              </details>
            ))}
          {summaries
            .filter(
              (s) =>
                !models.some(
                  (m) => m.id === s.attempt_id && m.reasoning_summary,
                ),
            )
            .map((summary) => (
              <details className="trace-item" key={summary.attempt_id} open>
                <summary>
                  {summary.incomplete ||
                  ["succeeded", "failed", "canceled"].includes(run.status) ||
                  models.some(
                    (m) =>
                      m.id === summary.attempt_id && m.status !== "running",
                  )
                    ? "推理摘要 · 部分内容"
                    : "推理摘要 · 接收中"}
                </summary>
                <p style={{ whiteSpace: "pre-wrap" }}>{summary.text}</p>
              </details>
            ))}
          {!summaries.length && !models.some((m) => m.reasoning_summary) && (
            <p className="muted-text">
              暂无摘要。可在 Responses 模型配置中开启调试推理摘要。
            </p>
          )}
        </>
      )}
      <h4>
        模型调用 <span>{models.length}</span>
      </h4>
      {models.length ? (
        models.map((model, index) => (
          <details className="trace-item" key={model.id || index}>
            <summary>
              {String(model.model_id || `模型调用 ${index + 1}`)}
              <span>
                {[
                  model.reasoning_effort,
                  model.status,
                  typeof model.reasoning_tokens === "number"
                    ? `${model.reasoning_tokens} 推理 Token`
                    : null,
                  model.finished_at && model.started_at
                    ? `${((Date.parse(String(model.finished_at)) - Date.parse(String(model.started_at))) / 1000).toFixed(1)} 秒`
                    : null,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            </summary>
            <pre>
              {JSON.stringify(
                { ...model, reasoning_summary: undefined },
                null,
                2,
              )}
            </pre>
          </details>
        ))
      ) : (
        <p className="muted-text">尚无模型调用记录</p>
      )}
      <h4>
        工具执行 <span>{tools.length}</span>
      </h4>
      {tools.length ? (
        tools.map((tool) => (
          <details className="trace-item" key={tool.id}>
            <summary>
              {tool.skill_name
                ? `读取 Skill · ${String(tool.skill_name)}`
                : String(tool.tool_name || tool.name || tool.id)}
              <span>{String(tool.confirmation || tool.state || "")}</span>
            </summary>
            <pre>{JSON.stringify(tool, null, 2)}</pre>
            <button
              className="text-button"
              onClick={async () => {
                try {
                  const data = await api.request(
                    api.projectPath(`/tool-invocations/${tool.id}/logs`),
                  );
                  setLogs((v) => ({ ...v, [tool.id]: data }));
                } catch (e) {
                  setError(errorText(e));
                }
              }}
            >
              读取受控日志
            </button>
            {logs[tool.id] !== undefined && (
              <pre>{JSON.stringify(logs[tool.id], null, 2)}</pre>
            )}
          </details>
        ))
      ) : (
        <p className="muted-text">尚无工具执行</p>
      )}
      <h4>
        产物 <span>{artifacts.length}</span>
      </h4>
      {artifacts.map((a) => (
        <button
          className="artifact-download"
          key={a.id}
          onClick={async () => {
            try {
              await api.download(
                api.projectPath(`/artifacts/${a.id}/content`),
                String(a.filename || a.id),
              );
            } catch (e) {
              setError(errorText(e));
            }
          }}
        >
          <Download size={16} />
          <span>{String(a.filename || a.id)}</span>
          <small>{String(a.size || 0)} B</small>
        </button>
      ))}
    </div>
  );
}
