import { Fragment, useState, type ReactNode } from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import type { Api } from "./api";
import { Notice } from "./components";
import {
  ReasoningActivity,
  reasoningSummaryNote,
  useActivityLogs,
} from "./RunActivity";
import { ToolActivityItem } from "./ToolActivity";
import type { Message, Run } from "./types";
import type { Draft } from "./useConversation";
import { useRunTrace, type RunTraceData } from "./useRunTrace";

function addAt(
  positions: Map<string, ReactNode[]>,
  id: string,
  item: ReactNode,
) {
  const current = positions.get(id);
  if (current) current.push(item);
  else positions.set(id, [item]);
}

export function WorkbenchTurn({
  api,
  run,
  messages,
  visible,
  drafts,
  summaries,
  autoOpen,
  shared,
  revision,
}: {
  api: Api;
  run?: Run;
  messages: Message[];
  visible: Set<string>;
  drafts: Draft[];
  summaries: Draft[];
  autoOpen: boolean;
  shared?: RunTraceData;
  revision?: string;
}) {
  const [choice, setChoice] = useState<boolean>();
  const expanded = choice ?? autoOpen;
  const debugging = run?.trigger_type === "debug";
  const local = useRunTrace(
    api,
    expanded && debugging && !shared ? run : undefined,
    revision,
  );
  const trace = shared || local;
  const { logs, error, loadToolLogs } = useActivityLogs(api);
  const before = new Map<string, ReactNode[]>();
  const after = new Map<string, ReactNode[]>();
  const trailingTools: ReactNode[] = [];
  const trailingSummaries: ReactNode[] = [];
  const assistants = messages.filter((message) => message.role === "assistant");
  const newestAssistants = assistants.slice().reverse();
  const assistantIds = new Set(assistants.map((message) => message.id));
  const calls = new Map<string, string>();
  for (const message of assistants)
    for (const call of message.tool_calls || []) calls.set(call.id, message.id);
  const shownTools = trace.tools.filter(
    (tool) => tool.state !== "pending" || tool.result,
  );
  const numberOfCalls = Math.max(
    trace.tools.length,
    assistants.reduce(
      (sum, message) => sum + (message.tool_calls?.length || 0),
      0,
    ),
  );

  if (run && debugging && expanded) {
    const byAttempt = new Map(trace.models.map((model) => [model.id, model]));
    for (const tool of shownTools) {
      const messageId = byAttempt.get(String(tool.attempt_id))?.message_id;
      const anchor =
        typeof messageId === "string" && assistantIds.has(messageId)
          ? messageId
          : calls.get(String(tool.tool_call_id)) ||
            newestAssistants.find(
              (message) =>
                Date.parse(message.created_at) <=
                Date.parse(String(tool.created_at)),
            )?.id;
      const item = (
        <ToolActivityItem
          key={tool.id}
          tool={tool}
          log={logs[tool.id]}
          onLogs={loadToolLogs}
        />
      );
      if (anchor) addAt(after, anchor, item);
      else trailingTools.push(item);
    }
    const draftIds = new Set(drafts.map((draft) => draft.message_id));
    const streamed = new Map(
      summaries.map((draft) => [draft.attempt_id, draft]),
    );
    const attempts = new Set([...byAttempt.keys(), ...streamed.keys()]);
    for (const id of attempts) {
      const model = byAttempt.get(id);
      const draft = streamed.get(id);
      if (!model?.reasoning_summary && !draft) continue;
      const messageId =
        draft?.message_id ||
        (typeof model?.message_id === "string" ? model.message_id : "");
      const started = Date.parse(String(model?.started_at));
      const anchor =
        assistantIds.has(messageId) || draftIds.has(messageId)
          ? messageId
          : model?.status === "running" || draft
            ? undefined
            : assistants.find(
                (message) =>
                  !Number.isFinite(started) ||
                  Date.parse(message.created_at) >= started,
              )?.id;
      const item = (
        <ReasoningActivity key={id} run={run} model={model} draft={draft} />
      );
      if (anchor) addAt(before, anchor, item);
      else trailingSummaries.push(item);
    }
  }

  const inputId = messages.find((message) => message.role === "user")?.id;
  return (
    <div className="debug-turn">
      {messages.map((message) => (
        <Fragment key={message.id}>
          {before.get(message.id)}
          {visible.has(message.id) && (
            <article className={`debug-message ${message.role}`}>
              <span>{message.role === "user" ? "你" : "Agent"}</span>
              <div className="markdown">
                {message.content.map((block, index) =>
                  block.type === "text" ? (
                    <ReactMarkdown key={index} remarkPlugins={[remarkGfm]}>
                      {block.text || ""}
                    </ReactMarkdown>
                  ) : block.type === "file_ref" && block.file_id ? (
                    <small key={index}>附件 · {block.file_id}</small>
                  ) : null,
                )}
              </div>
            </article>
          )}
          {run && debugging && message.id === inputId && (
            <>
              <button
                type="button"
                className="debug-run-trace"
                id={`debug-trace-${run.id}`}
                aria-expanded={expanded}
                onClick={() => setChoice(!expanded)}
              >
                运行过程{numberOfCalls ? ` · ${numberOfCalls} 次工具调用` : ""}
              </button>
              {expanded && (
                <>
                  {(trace.error || error) && (
                    <Notice>{trace.error || error}</Notice>
                  )}
                  {trace.loading ? (
                    <p className="muted-text">正在加载运行过程…</p>
                  ) : (
                    <>
                      {!shownTools.length && (
                        <p className="muted-text">尚无工具执行</p>
                      )}
                      {!summaries.length &&
                        !trace.models.some(
                          (model) => model.reasoning_summary,
                        ) && (
                          <p className="muted-text">
                            {reasoningSummaryNote(trace.models)}
                          </p>
                        )}
                    </>
                  )}
                </>
              )}
            </>
          )}
          {after.get(message.id)}
        </Fragment>
      ))}
      {trailingTools}
      {trailingSummaries}
      {drafts.map((draft) => (
        <Fragment key={draft.message_id}>
          {before.get(draft.message_id)}
          <article className="debug-message assistant streaming">
            <span>Agent · 生成中</span>
            <div className="markdown">
              <ReactMarkdown remarkPlugins={[remarkGfm]}>
                {draft.text || "正在思考…"}
              </ReactMarkdown>
            </div>
          </article>
        </Fragment>
      ))}
    </div>
  );
}
