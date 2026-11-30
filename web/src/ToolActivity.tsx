import type { Resource } from "./types";

interface FileChange {
  path: string;
  change: string;
}
interface Trace {
  command?: string;
  path?: string;
  skill_name?: string;
  stdout?: string;
  stderr?: string;
  output_limited?: boolean;
  workspace_changes?: { files: FileChange[]; limited?: boolean };
}
interface Result {
  exit_code: number;
  error_code?: string;
  timed_out?: boolean;
  canceled?: boolean;
}
const toolLabels: Record<string, string> = {
  shell: "执行命令",
  skill_read: "读取 Skill",
  read_file: "读取文件",
  write_file: "写入文件",
  edit_file: "编辑文件",
  publish_artifact: "发布产物",
};
const changeLabels: Record<string, string> = {
  created: "新增",
  modified: "修改",
  deleted: "删除",
  written: "写入",
};

function activityStatus(tool: Resource, result: Result | undefined) {
  if (tool.confirmation === "uncertain" || tool.confirmation === "abandoned")
    return "结果未确认";
  if (tool.state === "running") return "执行中";
  if (!result) return "等待执行";
  if (result.timed_out) return "超时";
  if (result.canceled) return "已取消";
  return result.exit_code === 0 && !result.error_code ? "成功" : "失败";
}

export function ToolActivityItem({
  tool,
  log,
  onLogs,
}: {
  tool: Resource;
  log: unknown;
  onLogs: (id: string) => void;
}) {
  const trace = tool.trace as Trace | undefined;
  const result = tool.result as Result | undefined;
  const name = String(tool.tool_name || tool.id);
  const skill = trace?.skill_name || tool.skill_name;
  const label = toolLabels[name] || (trace?.command ? "执行命令" : name);
  const status = activityStatus(tool, result);
  const files = trace?.workspace_changes;
  return (
    <details className="trace-item tool-activity" data-status={status} open>
      <summary>
        <strong>{skill ? `${label} · ${String(skill)}` : label}</strong>
        <span>
          {status === "成功" && trace?.stderr
            ? "退出码 0 · 有错误输出"
            : status}
        </span>
      </summary>
      <div className="tool-activity-body">
        {trace?.path && <code className="tool-path">{trace.path}</code>}
        {trace?.command && <pre className="tool-command">{trace.command}</pre>}
        {result && (
          <p className="muted-text">
            {tool.start_authorized === false
              ? "执行未启动"
              : `退出码 ${result.exit_code}`}
            {result.error_code && ` · ${result.error_code}`}
          </p>
        )}
        {files && (files.files.length > 0 || files.limited) && (
          <div>
            <h5>文件变化</h5>
            {files.files.length > 0 && (
              <ul>
                {files.files.map((file, i) => (
                  <li key={i}>
                    <span>{changeLabels[file.change] || file.change}</span>
                    <code>{file.path}</code>
                  </li>
                ))}
              </ul>
            )}
            {files.limited && (
              <p className="muted-text">文件变化记录不完整。</p>
            )}
          </div>
        )}
        {trace?.stdout && (
          <div>
            <h5>标准输出</h5>
            <pre>{trace.stdout}</pre>
          </div>
        )}
        {trace?.stderr && (
          <div>
            <h5>错误输出</h5>
            <pre>{trace.stderr}</pre>
          </div>
        )}
        {trace?.output_limited && <p className="muted-text">输出已截断。</p>}
        {result && (
          <button className="text-button" onClick={() => onLogs(tool.id)}>
            读取受控日志
          </button>
        )}
        {log !== undefined && <pre>{JSON.stringify(log, null, 2)}</pre>}
      </div>
    </details>
  );
}

export function ToolActivity({
  tools,
  logs,
  onLogs,
}: {
  tools: Resource[];
  logs: Record<string, unknown>;
  onLogs: (id: string) => void;
}) {
  return (
    <>
      <h4>
        执行活动 <span>{tools.length}</span>
      </h4>
      {tools.length ? (
        tools.map((tool) => (
          <ToolActivityItem
            key={tool.id}
            tool={tool}
            log={logs[tool.id]}
            onLogs={onLogs}
          />
        ))
      ) : (
        <p className="muted-text">尚无工具执行</p>
      )}
    </>
  );
}
