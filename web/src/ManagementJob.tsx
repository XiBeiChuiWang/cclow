import { useEffect, useRef, useState } from "react";
import { RefreshCw, XCircle } from "lucide-react";
import { Api, errorText } from "./api";
import { Notice, Status } from "./components";
import { useList } from "./useLoad";
import "./capabilities.css";
export interface ManagementJob {
  id: string;
  kind: string;
  status: string;
  logs?: string;
  created_at?: string;
  result?: Record<string, unknown>;
  error?: { code: string; message: string };
}
const terminal = new Set([
  "succeeded",
  "failed",
  "canceled",
  "needs_attention",
]);
export function JobPanel({
  api,
  initial,
  collectionPath = api.projectPath("/management-jobs"),
  onComplete,
}: {
  api: Api;
  initial: ManagementJob;
  collectionPath?: string;
  onComplete?: (job: ManagementJob) => void;
}) {
  const [job, setJob] = useState(initial),
    [error, setError] = useState("");
  const complete = useRef(onComplete),
    reported = useRef("");
  complete.current = onComplete;
  useEffect(() => {
    setJob(initial);
    reported.current = "";
    setError("");
  }, [initial]);
  useEffect(() => {
    const c = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const load = async () => {
      try {
        const value = await api.request<ManagementJob>(
          `${collectionPath}/${initial.id}`,
          { signal: c.signal },
        );
        if (!c.signal.aborted) {
          setJob(value);
          if (!terminal.has(value.status)) timer = setTimeout(load, 1000);
        }
      } catch (e) {
        if (!c.signal.aborted) setError(errorText(e));
      }
    };
    if (!terminal.has(initial.status)) void load();
    return () => {
      c.abort();
      clearTimeout(timer);
    };
  }, [api, collectionPath, initial.id, initial.status]);
  useEffect(() => {
    if (terminal.has(job.status) && reported.current !== job.id) {
      reported.current = job.id;
      complete.current?.(job);
    }
  }, [job]);
  const cancel = async () => {
    try {
      setJob(
        await api.request<ManagementJob>(
          `${collectionPath}/${job.id}/cancellations`,
          { method: "POST", body: {} },
        ),
      );
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <section className="panel capability-job" aria-label="管理任务">
      <div className="section-title">
        <div>
          <h3>任务进度</h3>
          <small>{job.id}</small>
        </div>
        <div className="button-row">
          <Status
            value={job.status}
            label={job.status === "succeeded" ? "已完成" : undefined}
          />
          {!terminal.has(job.status) && (
            <button className="button" onClick={cancel}>
              <XCircle size={15} />
              停止任务
            </button>
          )}
        </div>
      </div>
      {error && <Notice>{error}</Notice>}
      {job.error && <Notice>{job.error.message}</Notice>}
      {job.status === "needs_attention" && (
        <Notice>
          服务中断后无法确认执行结果。请检查环境后重新提交，系统不会自动重复安装或登录。
        </Notice>
      )}
      <pre className="capability-log" aria-label="任务日志">
        {job.logs || "任务已提交，等待执行…"}
      </pre>
    </section>
  );
}
export function ManagementHistory({
  api,
  collectionPath = api.projectPath("/management-jobs"),
}: {
  api: Api;
  collectionPath?: string;
}) {
  const global = !api.tenantId;
  const data = useList<ManagementJob>(api, `${collectionPath}?limit=10`, {
    firstPageOnly: global,
  });
  const [job, setJob] = useState<ManagementJob | null>(null);
  if (!global && !data.items.length && !data.error && !job) return null;
  return (
    <details className="panel capability-history">
      <summary>最近的安装与导入任务</summary>
      {data.error && <Notice>{data.error}</Notice>}
      <div className="capability-history-list">
        {global && !data.items.length && !data.error && (
          <p className="muted-text">
            {data.loading ? "正在加载…" : "暂无管理任务"}
          </p>
        )}
        {data.items.map((item) => (
          <button
            key={item.id}
            className="capability-history-row"
            onClick={() => setJob(item)}
          >
            <span>
              {(
                {
                  cli_install: "CLI 安装",
                  cli_install_shared: "公共 CLI 安装",
                  cli_check: "软件检查",
                  skill_import: "Skill 导入",
                  cli_login: "账号登录",
                  cli_status: "登录检查",
                  cli_logout: "退出登录",
                } as Record<string, string>
              )[item.kind] || item.kind}
            </span>
            <small>{item.id}</small>
            <Status
              value={item.status}
              label={item.status === "succeeded" ? "已完成" : undefined}
            />
          </button>
        ))}
      </div>
      <button className="button" onClick={data.refresh}>
        <RefreshCw size={14} />
        刷新任务
      </button>
      {job && (
        <JobPanel
          api={api}
          initial={job}
          collectionPath={collectionPath}
          onComplete={data.refresh}
        />
      )}
    </details>
  );
}
