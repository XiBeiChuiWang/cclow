import { useState } from "react";
import { Api, errorText } from "./api";
import { Notice } from "./components";
import { ToolActivity } from "./ToolActivity";
import type { Resource, Run } from "./types";
import type { RunTraceData } from "./useRunTrace";

export interface ReasoningDraft {
  attempt_id: string;
  text: string;
  incomplete?: boolean;
}

export function ReasoningActivity({
  run,
  model,
  draft,
}: {
  run: Run;
  model?: Resource;
  draft?: ReasoningDraft;
}) {
  const stored =
    typeof model?.reasoning_summary === "string" ? model.reasoning_summary : "";
  if (!stored && !draft) return null;
  const label = stored
    ? `推理摘要 · 模型调用 ${String(model?.attempt_number || 1)}`
    : draft?.incomplete ||
        ["succeeded", "failed", "canceled"].includes(run.status) ||
        (model?.status && model.status !== "running")
      ? "推理摘要 · 部分内容"
      : "推理摘要 · 接收中";
  return (
    <details className="trace-item reasoning-activity" open>
      <summary>{label}</summary>
      <p className="reasoning-text">{stored || draft?.text}</p>
    </details>
  );
}

export function useActivityLogs(api: Api) {
  const [logs, setLogs] = useState<Record<string, unknown>>({});
  const [error, setError] = useState("");
  const loadToolLogs = async (id: string) => {
    setError("");
    try {
      const log = await api.request(
        api.projectPath(`/tool-invocations/${id}/logs`),
      );
      setLogs((old) => ({ ...old, [id]: log }));
    } catch (err) {
      setError(errorText(err));
    }
  };
  return { logs, error, loadToolLogs };
}

export function reasoningSummaryNote(models: Resource[]) {
  const latest = models[models.length - 1];
  if (latest?.reasoning_summary_status === "requested") {
    if (latest.status === "succeeded")
      return "模型未返回推理摘要。本次调用已请求摘要。";
    if (latest.status === "running") return "已请求推理摘要，等待模型返回。";
  } else if (latest?.reasoning_summary_status === "disabled") {
    return "本次调用未开启推理摘要。";
  } else if (latest?.reasoning_summary_status === "unsupported") {
    return "当前模型协议未接入推理摘要。";
  }
  return "暂无推理摘要。";
}

export function RunActivity({
  api,
  run,
  trace,
  summaries,
}: {
  api: Api;
  run: Run;
  trace: RunTraceData;
  summaries: ReasoningDraft[];
}) {
  const { logs, error, loadToolLogs } = useActivityLogs(api);
  const { models, tools } = trace;
  return (
    <div className="run-activity">
      {(trace.error || error) && <Notice>{trace.error || error}</Notice>}
      {trace.loading ? (
        <p className="muted-text">正在加载运行过程…</p>
      ) : (
        <ToolActivity tools={tools} logs={logs} onLogs={loadToolLogs} />
      )}
      <h4>推理摘要</h4>
      {models
        .filter((m) => m.reasoning_summary)
        .map((model) => (
          <ReasoningActivity key={model.id} run={run} model={model} />
        ))}
      {summaries
        .filter(
          (s) =>
            !models.some((m) => m.id === s.attempt_id && m.reasoning_summary),
        )
        .map((summary) => (
          <ReasoningActivity
            key={summary.attempt_id}
            run={run}
            model={models.find((m) => m.id === summary.attempt_id)}
            draft={summary}
          />
        ))}
      {!trace.loading &&
        !summaries.length &&
        !models.some((m) => m.reasoning_summary) && (
          <p className="muted-text">{reasoningSummaryNote(models)}</p>
        )}
    </div>
  );
}
