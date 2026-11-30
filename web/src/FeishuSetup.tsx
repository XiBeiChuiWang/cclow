import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { Api, errorText } from "./api";
import { Notice } from "./components";
import type { Page, Resource } from "./types";
interface Status {
  status: string;
  mode?: string;
  last_event_at?: string;
  error_code?: string;
}
const statuses: Record<string, string> = {
  connected: "已连接飞书",
  connecting: "正在连接",
  reconnecting: "断线重连中",
  disconnected: "连接已断开",
  error: "连接失败",
  disabled: "已停用",
  webhook: "HTTP 回调模式",
};
export function FeishuSetup({
  api,
  bindings,
}: {
  api: Api;
  bindings: Resource[];
}) {
  const bots = bindings.filter((b) => b.kind === "feishu");
  const [publicURL, setPublicURL] = useState("");
  useEffect(() => {
    const c = new AbortController();
    void api
      .request<{ public_url?: string }>("/admin/v1/info", { signal: c.signal })
      .then((v) => {
        if (!c.signal.aborted) setPublicURL(v.public_url || "");
      })
      .catch(() => {});
    return () => c.abort();
  }, [api]);
  if (!bots.length)
    return (
      <section className="panel settings-card">
        <h2>连接飞书机器人</h2>
        <p>
          新建接入渠道，选择飞书机器人并绑定
          Agent。推荐长连接，本机能访问飞书即可。
        </p>
      </section>
    );
  const callbackBots = bots.filter(
    (b) => (b.feishu as { mode?: string } | undefined)?.mode !== "websocket",
  );
  return (
    <section className="panel settings-card feishu-setup">
      <h2>飞书接入向导</h2>
      <ol className="capability-steps">
        <li>
          在飞书开放平台创建企业自建应用，启用机器人，配置接收消息和发送消息权限。建议同时开通“发送、删除消息表情回复”（im:message.reactions:write_only）。
        </li>
        <li>
          在本页新建接入渠道，选择 Agent，填写 App ID 和 App
          Secret。一个机器人对应一个接入。
        </li>
        <li>
          在飞书开放平台「事件与回调」选择与后台一致的接收方式，订阅{" "}
          <code>im.message.receive_v1</code>。
        </li>
        <li>
          发布应用版本并设置可用范围，然后私聊机器人；群聊默认需要 @ 机器人。
        </li>
      </ol>
      <p className="capability-help">
        长连接由服务主动连接飞书，无需公网地址或内网穿透。私聊、群聊和话题分别保存上下文；个人
        CLI 授权请在私聊完成。
      </p>
      {callbackBots.length > 0 && (
        <label className="field">
          <span>核心服务公网地址</span>
          <input
            aria-label="核心服务公网地址"
            type="url"
            placeholder="https://能访问 Core ingress 的公网域名"
            value={publicURL}
            onChange={(e) => setPublicURL(e.target.value.replace(/\/+$/, ""))}
          />
          <small>
            仅用于展示 HTTP 回调地址；修改此处不会更改部署配置。管理 Web 不转发
            ingress。
          </small>
        </label>
      )}
      {bots.map((b) => (
        <BotStatus key={b.id} api={api} binding={b} publicURL={publicURL} />
      ))}
      <p className="capability-help">
        收到消息后先显示处理中表情，任务结束后撤销并发送正式回复；表情权限未开通时，先回复“收到，正在处理…”。“检查”仅验证应用凭证。
      </p>
    </section>
  );
}
function BotStatus({
  api,
  binding,
  publicURL,
}: {
  api: Api;
  binding: Resource;
  publicURL: string;
}) {
  const mode =
    (binding.feishu as { mode?: string } | undefined)?.mode || "webhook";
  const [status, setStatus] = useState<Status | null>(null),
    [run, setRun] = useState<Resource | null>(null),
    [delivery, setDelivery] = useState<Resource | null>(null),
    [error, setError] = useState(""),
    [generation, refresh] = useState(0);
  useEffect(() => {
    const c = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const [state, runs] = await Promise.all([
          api.request<Status>(
            api.projectPath(
              `/channel-bindings/${encodeURIComponent(binding.id)}/connection`,
            ),
            { signal: c.signal },
          ),
          api.request<Page<Resource>>(
            api.projectPath(
              `/runs?binding_id=${encodeURIComponent(binding.id)}&limit=1`,
            ),
            { signal: c.signal },
          ),
        ]);
        const latestRun = runs.items[0];
        const deliveries = latestRun
          ? await api.request<Page<Resource>>(
              api.projectPath(
                `/deliveries?binding_id=${encodeURIComponent(binding.id)}&run_id=${encodeURIComponent(latestRun.id)}&limit=100`,
              ),
              { signal: c.signal },
            )
          : { items: [] };
        if (!c.signal.aborted) {
          setStatus(state);
          setRun(runs.items[0] || null);
          setDelivery(
            deliveries.items.find(
              (d) => !String(d.event_type || "").startsWith("channel.feishu."),
            ) || null,
          );
          setError("");
        }
      } catch (e) {
        if (!c.signal.aborted) setError(errorText(e));
      } finally {
        if (!c.signal.aborted) timer = setTimeout(poll, 5000);
      }
    };
    void poll();
    return () => {
      c.abort();
      clearTimeout(timer);
    };
  }, [api, binding.id, binding.version, generation]);
  return (
    <article className="capability-card">
      <div className="capability-row">
        <strong>{binding.id}</strong>
        <span className="badge">
          {mode === "websocket" ? "长连接" : "HTTP 回调"}
        </span>
        <button
          className="icon-button"
          aria-label={`刷新 ${binding.id} 状态`}
          onClick={() => refresh((v) => v + 1)}
        >
          <RefreshCw size={15} />
        </button>
      </div>
      <div className="capability-meta">
        <span>{statuses[status?.status || ""] || "正在读取连接状态…"}</span>
        {status?.last_event_at && (
          <span>
            最近消息：{new Date(status.last_event_at).toLocaleString()}
          </span>
        )}
      </div>
      {status?.error_code && (
        <Notice>
          {status.error_code}：请检查应用凭证、网络和飞书侧订阅配置。
        </Notice>
      )}
      {mode === "webhook" && (
        <div className="callback-row">
          <code>
            {publicURL || "$CORE_PUBLIC_URL"}/ingress/v1/feishu/{binding.id}
            /events
          </code>
        </div>
      )}
      <div className="capability-meta">
        <span>
          {!run
            ? "等待第一条消息"
            : run.status === "succeeded"
              ? "任务已完成"
              : run.status === "failed"
                ? "任务失败"
                : `任务状态：${String(run.status)}`}
        </span>
        <span>
          {!delivery
            ? "暂无回复投递"
            : delivery.status === "delivered"
              ? "回复已送达"
              : `回复状态：${String(delivery.status)}`}
        </span>
      </div>
      {run && (
        <a href={`#/p/${encodeURIComponent(api.tenantId)}/runs`}>
          查看运行记录 · {run.id}
        </a>
      )}
      {error && <Notice>{error}</Notice>}
    </article>
  );
}
