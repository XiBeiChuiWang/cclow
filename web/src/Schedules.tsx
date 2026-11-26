import { useEffect, useRef, useState } from "react";
import {
  CalendarClock,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Trash2,
} from "lucide-react";
import { Api, errorText } from "./api";
import {
  Empty,
  Loading,
  Modal,
  Notice,
  PageHeading,
  Status,
} from "./components";
import { ResourceForm } from "./ResourceForm";
import { useList } from "./useLoad";
import type { Resource } from "./types";
export interface Schedule extends Resource {
  name?: string;
  enabled: boolean;
  generation: number;
  trigger: { type: string; expression?: string; interval_seconds?: number };
  next_run_at: string;
  agent_id: string;
  binding_id: string;
}
export function scheduleETag(
  schedule: Pick<Schedule, "version" | "generation">,
) {
  return `"s${schedule.version}-g${schedule.generation}"`;
}
export function Schedules({ api }: { api: Api }) {
  const data = useList<Schedule>(api, "/v1/schedules?limit=100");
  const [editor, setEditor] = useState<Schedule | "new" | null>(null),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [busy, setBusy] = useState(""),
    [history, setHistory] = useState<Schedule | null>(null);
  const controller = useRef(new AbortController());
  useEffect(() => {
    const next = new AbortController();
    controller.current = next;
    return () => next.abort();
  }, []);
  const mutate = async (
    schedule: Schedule,
    action: "toggle" | "delete" | "trigger",
  ) => {
    if (
      action !== "toggle" &&
      !window.confirm(
        action === "delete"
          ? `删除定时任务 ${schedule.name || schedule.id}？`
          : `立即运行 ${schedule.name || schedule.id}？`,
      )
    )
      return;
    setBusy(schedule.id);
    setError("");
    setNotice("");
    const signal = controller.current.signal;
    try {
      const result = await api.request<{ id: string }>(
        `/v1/schedules/${encodeURIComponent(schedule.id)}${action === "trigger" ? "/triggers" : ""}`,
        {
          purpose: "config",
          method:
            action === "trigger"
              ? "POST"
              : action === "delete"
                ? "DELETE"
                : "PATCH",
          body:
            action === "trigger"
              ? {}
              : action === "toggle"
                ? { enabled: !schedule.enabled }
                : undefined,
          version: action === "trigger" ? undefined : scheduleETag(schedule),
          signal,
        },
      );
      if (signal.aborted) return;
      setNotice(
        action === "trigger"
          ? `任务已提交，运行 ID：${result.id}`
          : action === "delete"
            ? "定时任务已删除"
            : "定时任务状态已更新",
      );
      data.refresh();
    } catch (e) {
      if (!signal.aborted) setError(errorText(e));
    } finally {
      if (!signal.aborted) setBusy("");
    }
  };
  return (
    <div className="settings-page">
      <PageHeading
        title="定时任务"
        description="按时间安排 Agent 工作，支持 Cron 和固定间隔。"
        action={
          <>
            <button className="button" onClick={data.refresh}>
              <RefreshCw size={15} />
              刷新
            </button>
            <button className="button primary" onClick={() => setEditor("new")}>
              <Plus size={16} />
              添加任务
            </button>
          </>
        }
      />
      {(error || data.error) && <Notice>{error || data.error}</Notice>}
      {notice && <Notice success>{notice}</Notice>}
      <section className="panel">
        {data.loading ? (
          <Loading />
        ) : !data.items.length ? (
          <Empty
            icon={<CalendarClock size={26} />}
            title="让 Agent 按时开始工作"
            action={
              <button className="button" onClick={() => setEditor("new")}>
                添加第一个定时任务
              </button>
            }
          >
            例如每天整理资料、定期检索知识或生成报告。
          </Empty>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>任务</th>
                  <th>触发规则</th>
                  <th>下次运行</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((schedule) => (
                  <tr key={schedule.id}>
                    <td>
                      <div className="resource-name">
                        <span className="resource-icon">
                          <CalendarClock size={18} />
                        </span>
                        <div>
                          <strong>{schedule.name || schedule.id}</strong>
                          <small>
                            {schedule.agent_id} ·{" "}
                            {schedule.enabled ? "已启用" : "已暂停"}
                          </small>
                        </div>
                      </div>
                    </td>
                    <td>
                      <code>
                        {schedule.trigger.type === "cron"
                          ? schedule.trigger.expression
                          : `每 ${schedule.trigger.interval_seconds} 秒`}
                      </code>
                    </td>
                    <td>
                      <span className="cell-description">
                        {schedule.enabled
                          ? new Date(schedule.next_run_at).toLocaleString(
                              "zh-CN",
                            )
                          : "暂停中"}
                      </span>
                    </td>
                    <td>
                      <div className="table-actions">
                        <button
                          className="text-button"
                          onClick={() => setHistory(schedule)}
                        >
                          记录
                        </button>
                        <button
                          className="text-button"
                          onClick={() => setEditor(schedule)}
                        >
                          编辑
                        </button>
                        <button
                          className="icon-button"
                          disabled={!!busy}
                          aria-label={`${schedule.enabled ? "暂停" : "启用"} ${schedule.id}`}
                          onClick={() => mutate(schedule, "toggle")}
                        >
                          {schedule.enabled ? (
                            <Pause size={15} />
                          ) : (
                            <Play size={15} />
                          )}
                        </button>
                        <button
                          className="icon-button"
                          disabled={!!busy}
                          aria-label={`立即触发 ${schedule.id}`}
                          onClick={() => mutate(schedule, "trigger")}
                        >
                          <Play size={15} />
                        </button>
                        <button
                          className="icon-button"
                          disabled={!!busy}
                          aria-label={`删除 ${schedule.id}`}
                          onClick={() => mutate(schedule, "delete")}
                        >
                          <Trash2 size={15} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      {editor && (
        <ResourceForm
          api={api}
          kind="schedules"
          title="定时任务"
          resource={editor === "new" ? undefined : editor}
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null);
            data.refresh();
          }}
        />
      )}{" "}
      {history && (
        <Firings
          api={api}
          schedule={history}
          onClose={() => setHistory(null)}
        />
      )}
    </div>
  );
}
function Firings({
  api,
  schedule,
  onClose,
}: {
  api: Api;
  schedule: Schedule;
  onClose: () => void;
}) {
  const data = useList<Resource>(
    api,
    `/v1/schedules/${encodeURIComponent(schedule.id)}/firings?limit=100`,
  );
  return (
    <Modal
      title="触发记录"
      subtitle={schedule.name || schedule.id}
      onClose={onClose}
      wide
    >
      <div className="modal-body">
        {data.error && <Notice>{data.error}</Notice>}
        {data.loading ? (
          <Loading />
        ) : !data.items.length ? (
          <Empty title="暂无触发记录" />
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>状态</th>
                  <th>运行 ID</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((item) => (
                  <tr key={item.id}>
                    <td>
                      {new Date(String(item.occurred_at)).toLocaleString(
                        "zh-CN",
                      )}
                    </td>
                    <td>
                      <Status value={String(item.status)} />
                    </td>
                    <td>
                      <span className="inline-code">
                        {String(item.run_id || item.reason || "—")}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Modal>
  );
}
