import { useState } from "react";
import { CalendarClock, Plus, RefreshCw } from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Loading, Notice, PageHeading } from "./components";
import { ResourceForm } from "./ResourceForm";
import { useList } from "./useLoad";
import type { Resource } from "./types";
export function Schedules({ api }: { api: Api }) {
  const base = api.projectPath("/schedules"),
    data = useList<Resource>(api, base + "?limit=100");
  const [editor, setEditor] = useState<Resource | "new" | null>(null),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [busy, setBusy] = useState("");
  const action = async (item: Resource, kind: "trigger" | "retire") => {
    setBusy(item.id);
    setError("");
    try {
      if (kind === "trigger") {
        const run = await api.request<Resource>(`${base}/${item.id}/triggers`, {
          method: "POST",
          body: {},
        });
        setNotice(`已提交真实任务 ${run.id}，可到运行记录查看。`);
      } else {
        if (!window.confirm(`退役计划 ${item.id}？`)) return;
        await api.request(`${base}/${item.id}`, {
          method: "DELETE",
          version: `"s${item.version}-g${item.generation}"`,
        });
      }
      data.refresh();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy("");
    }
  };
  return (
    <>
      <PageHeading
        eyebrow="自动运行"
        title="定时任务"
        description="按 Cron 或固定间隔调用已配置的 Agent，沿用正常执行队列和投递规则。"
        action={
          <>
            <button className="button" onClick={data.refresh}>
              <RefreshCw size={15} />
              刷新
            </button>
            <button className="button primary" onClick={() => setEditor("new")}>
              <Plus size={16} />
              新建计划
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
            icon={<CalendarClock size={27} />}
            title="还没有定时任务"
            action={
              <button className="button" onClick={() => setEditor("new")}>
                创建第一个计划
              </button>
            }
          >
            例如每日知识整理、后台巡检和定时飞书通知。
          </Empty>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>计划</th>
                  <th>规则 / 时区</th>
                  <th>Agent / 接入</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((item) => (
                  <tr key={item.id}>
                    <td>
                      <strong>{String(item.name || item.id)}</strong>
                      <small>{item.id}</small>
                    </td>
                    <td>
                      {String(
                        (item.trigger as Resource).expression ||
                          (item.trigger as Resource).interval_seconds + " 秒",
                      )}
                      <small>{String(item.timezone)}</small>
                    </td>
                    <td>
                      {String(item.agent_id)}
                      <small>{String(item.binding_id)}</small>
                    </td>
                    <td>
                      <span className="status-pill">
                        {item.migration_required
                          ? "需要迁移"
                          : item.enabled
                            ? "启用"
                            : "停用"}
                      </span>
                    </td>
                    <td>
                      <button
                        className="text-button"
                        disabled={busy === item.id || !item.enabled}
                        onClick={() => action(item, "trigger")}
                      >
                        立即执行
                      </button>
                      <button
                        className="text-button"
                        onClick={() => setEditor(item)}
                      >
                        配置
                      </button>
                      <button
                        className="text-button danger"
                        onClick={() => action(item, "retire")}
                      >
                        退役
                      </button>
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
      )}
    </>
  );
}
