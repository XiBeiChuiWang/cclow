import { useState } from 'react'
import type { FormEvent } from 'react'
import { Activity, ClipboardCopy, Download, KeyRound, Plus, RefreshCw } from 'lucide-react'
import { api, dateTime, downloadPath, errorText, params, rows, runPath } from './api'
import type { APIKey, Call, Run } from './api'
import { terminalStatuses } from './console'
import {
  Drawer,
  Empty,
  Field,
  Loading,
  Notice,
  PageHeading,
  Panel,
  Status,
  statuses,
  useResourceData,
} from './ui'

export const listRuns = (tenant: string) =>
  api<Run[] | { items: Run[] }>(runPath() + params({ tenant_id: tenant })).then(rows)

export function Runs({
  tenant,
  selected,
  onSelect,
}: {
  tenant: string
  selected: string
  onSelect: (value: string) => void
}) {
  const list = useResourceData(() => listRuns(tenant), [tenant])
  const [filter, setFilter] = useState('')
  const shown = list.data?.filter((item) => !filter || item.status === filter)
  return (
    <>
      <PageHeading
        title="运行记录"
        description="查看任务进度、调用详情和需要人工确认的工具结果。"
        actions={
          <button className="secondary" onClick={list.reload}>
            <RefreshCw size={16} />
            刷新
          </button>
        }
      />
      <div className="filters">
        <label>
          任务状态
          <select value={filter} onChange={(event) => setFilter(event.target.value)}>
            <option value="">全部</option>
            {['needs_attention', 'queued', 'running', 'succeeded', 'failed', 'canceled'].map((status) => (
              <option key={status} value={status}>
                {statuses[status]}
              </option>
            ))}
          </select>
        </label>
      </div>
      {list.error && <Notice message={list.error} />}
      {!list.data && !list.error && <Loading />}
      {shown && (
        <section className="surface">
          {shown.length ? (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>任务</th>
                    <th>Agent</th>
                    <th>状态</th>
                    <th>创建时间</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {shown.map((item) => (
                    <tr key={item.run_id}>
                      <td>
                        <strong className="truncate">
                          {item.input?.text || (item.kind === 'compaction' ? '压缩上下文' : item.run_id)}
                        </strong>
                        <small className="table-detail">
                          <code>{item.run_id}</code>
                        </small>
                      </td>
                      <td>{item.agent_id}</td>
                      <td>
                        <Status value={item.status} />
                      </td>
                      <td>{dateTime(item.created_at)}</td>
                      <td>
                        <button className="text-button" onClick={() => onSelect(item.run_id)}>
                          查看详情
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="暂无任务"
              description={filter ? '当前状态下没有任务。' : '工作台和应用提交的任务会出现在这里。'}
            />
          )}
        </section>
      )}
      {selected && (
        <Drawer title="任务详情" onClose={() => onSelect('')}>
          <RunDetail key={selected} tenant={tenant} id={selected} onChanged={list.reload} />
        </Drawer>
      )}
    </>
  )
}

function RunDetail({ tenant, id, onChanged }: { tenant: string; id: string; onChanged: () => void }) {
  const detail = useResourceData(() => api<Run>(runPath(id) + params({ tenant_id: tenant })), [tenant, id])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [callID, setCallID] = useState('')
  const [outcome, setOutcome] = useState('succeeded')
  const [reason, setReason] = useState('')
  const [result, setResult] = useState('')
  const run = detail.data
  if (!run) return detail.error ? <Notice message={detail.error} /> : <Loading />
  const unknown = (run.tools ?? []).filter((call) => ['unknown', 'needs_attention'].includes(call.state))
  const selectedCall = callID || unknown[0]?.id || ''
  async function submit(action: 'cancel' | 'resolve', event?: FormEvent) {
    event?.preventDefault()
    setBusy(true)
    setError('')
    try {
      const body =
        action === 'cancel'
          ? { tenant_id: tenant }
          : { tenant_id: tenant, call_id: selectedCall, outcome, reason, result }
      await api(runPath(id) + '/' + action, 'POST', body)
      setCallID('')
      setResult('')
      setReason('')
      detail.reload()
      onChanged()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="form-stack">
      <div className="detail-ident">
        <span className="card-icon violet">
          <Activity size={20} />
        </span>
        <div>
          <Status value={run.status} />
          <code>{run.run_id}</code>
        </div>
        <button className="text-button" onClick={detail.reload}>
          <RefreshCw size={15} />
          刷新
        </button>
      </div>
      {error && <Notice message={error} />}
      <dl className="facts detail-facts">
        <div>
          <dt>Agent</dt>
          <dd>{run.agent_id}</dd>
        </div>
        <div>
          <dt>会话</dt>
          <dd>
            <code>{run.conversation_id}</code>
          </dd>
        </div>
        <div>
          <dt>创建</dt>
          <dd>{dateTime(run.created_at)}</dd>
        </div>
        <div>
          <dt>开始</dt>
          <dd>{dateTime(run.started_at)}</dd>
        </div>
        <div>
          <dt>结束</dt>
          <dd>{dateTime(run.ended_at)}</dd>
        </div>
        <div>
          <dt>压缩次数</dt>
          <dd>{run.compactions ?? 0}</dd>
        </div>
      </dl>
      {run.error && (
        <Notice
          message={
            typeof run.error === 'string' ? run.error : run.error.message || run.error.code || '运行失败'
          }
        />
      )}
      {!terminalStatuses.includes(run.status) && run.status !== 'needs_attention' && (
        <button
          className="secondary fit"
          disabled={busy || run.cancel_requested}
          onClick={() => void submit('cancel')}
        >
          {run.cancel_requested ? '已请求取消' : '取消任务'}
        </button>
      )}
      {run.status === 'needs_attention' && (
        <Panel title="人工确认工具结果" detail="核对外部执行事实后提交结论，会话队列将继续。">
          <form className="form-stack" onSubmit={(event) => void submit('resolve', event)}>
            <div className="fields">
              <Field label="待确认调用">
                <select required value={selectedCall} onChange={(event) => setCallID(event.target.value)}>
                  {!unknown.length && <option value="">暂无可选调用</option>}
                  {unknown.map((call) => (
                    <option key={call.id} value={call.id}>
                      {call.name} · {call.id}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="核对结论">
                <select value={outcome} onChange={(event) => setOutcome(event.target.value)}>
                  <option value="succeeded">确认成功</option>
                  <option value="failed">确认失败</option>
                </select>
              </Field>
            </div>
            <Field label="核对依据">
              <textarea
                rows={2}
                required
                value={reason}
                onChange={(event) => setReason(event.target.value)}
              />
            </Field>
            <Field label="补录结果">
              <textarea rows={3} value={result} onChange={(event) => setResult(event.target.value)} />
            </Field>
            <button className="primary fit" type="submit" disabled={busy || !selectedCall}>
              提交确认
            </button>
          </form>
        </Panel>
      )}
      <Panel title="任务内容">
        <strong>输入</strong>
        <pre className="payload">{run.input?.text || '—'}</pre>
        <strong>回复</strong>
        <pre className="payload">{run.result?.text || '—'}</pre>
      </Panel>
      <Panel title="模型调用">
        {run.model_attempts?.length ? (
          <div className="attempts">
            {run.model_attempts.map((item) => (
              <div key={item.attempt_id}>
                <strong>{item.model}</strong>
                <Status value={item.state} />
                <small>
                  {item.purpose === 'summary' ? '摘要' : '主模型'} · Agent v{item.agent_version} · 模型 v
                  {item.model_version} · {dateTime(item.started_at)}
                </small>
              </div>
            ))}
          </div>
        ) : (
          <p className="quiet">暂无模型调用。</p>
        )}
      </Panel>
      <Panel title="工具执行">
        {run.tools?.length ? (
          <div className="attempts">
            {run.tools.map((item) => (
              <ToolDetail key={item.id} call={item} />
            ))}
          </div>
        ) : (
          <p className="quiet">暂无工具调用。</p>
        )}
      </Panel>
      {!!run.files?.length && (
        <Panel title="文件">
          {run.files.map((file) => (
            <a className="tag" key={file.id} href={downloadPath(file.id, tenant, run.conversation_id)}>
              <Download size={14} />
              {file.name}
            </a>
          ))}
        </Panel>
      )}
    </div>
  )
}
function ToolDetail({ call }: { call: Call }) {
  return (
    <details className="tool-detail">
      <summary>
        <strong>{call.name}</strong>
        <Status value={call.state} />
      </summary>
      <small>调用标识</small>
      <code>{call.id}</code>
      <small>参数</small>
      <pre className="payload">{JSON.stringify(call.arguments, null, 2)}</pre>
      <small>结算结果</small>
      <pre className="payload">{call.result || '—'}</pre>
    </details>
  )
}

export function Keys({ tenant }: { tenant: string }) {
  const list = useResourceData(
    () =>
      api<(APIKey | string)[] | { items: (APIKey | string)[] }>(
        '/keys' + params({ tenant_id: tenant }),
      ).then((response) =>
        rows(response).map((item) => (typeof item === 'string' ? { id: item, application_id: '' } : item)),
      ),
    [tenant],
  )
  const [show, setShow] = useState(false)
  const [app, setApp] = useState('')
  const [key, setKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState('')
  const [revoke, setRevoke] = useState<APIKey>()
  function open(application = '') {
    setShow(true)
    setKey('')
    setCopied(false)
    setApp(application)
    setError('')
  }
  async function issue(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const response = await api<{ key: string }>('/keys', 'POST', {
        tenant_id: tenant,
        application_id: app.trim(),
      })
      setKey(response.key)
      list.reload()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  async function remove() {
    setBusy(true)
    setError('')
    try {
      const id = revoke?.id ?? revoke?.key_id
      if (!id) throw new Error('未获取到凭证标识')
      await api('/keys/' + encodeURIComponent(id) + params({ tenant_id: tenant }), 'DELETE')
      setRevoke(undefined)
      list.reload()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(key)
      setCopied(true)
    } catch (err) {
      setError(errorText(err))
    }
  }
  return (
    <>
      <PageHeading
        title="应用凭证"
        description="签发和管理供业务后端接入 HTTP 与 SSE 的项目凭证。"
        actions={
          <button className="primary" onClick={() => open()}>
            <Plus size={17} />
            签发 Key
          </button>
        }
      />
      {list.error && <Notice message={list.error} />}
      {!list.data && !list.error && <Loading />}
      {list.data && (
        <section className="surface">
          {list.data.length ? (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>应用 ID</th>
                    <th>凭证标识</th>
                    <th>状态</th>
                    <th>签发时间</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {list.data.map((item) => (
                    <tr key={item.id ?? item.key_id}>
                      <td>
                        <strong>{item.application_id || '—'}</strong>
                      </td>
                      <td>
                        <code>{item.id ?? item.key_id}</code>
                      </td>
                      <td>
                        <Status value={item.enabled === false ? 'disabled' : 'enabled'} />
                      </td>
                      <td>{dateTime(item.created_at)}</td>
                      <td>
                        <div className="row-actions">
                          {item.application_id && (
                            <button className="text-button" onClick={() => open(item.application_id)}>
                              签发新 Key
                            </button>
                          )}
                          {item.enabled !== false && (
                            <button
                              className="text-button danger-text"
                              onClick={() => {
                                setError('')
                                setRevoke(item)
                              }}
                            >
                              撤销
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="暂无应用凭证"
              action={
                <button className="secondary" onClick={() => open()}>
                  <KeyRound size={16} />
                  签发 Key
                </button>
              }
            />
          )}
        </section>
      )}
      {show && (
        <Drawer
          title={key ? '凭证已签发' : '签发应用凭证'}
          onClose={() => {
            setShow(false)
            setKey('')
          }}
        >
          {key ? (
            <div className="form-stack">
              <Notice message="请保存此 Key。关闭后无法再次查看原值。" success />
              <Field label="应用 Key">
                <input readOnly value={key} onFocus={(event) => event.target.select()} />
              </Field>
              <button className="primary fit" onClick={copy}>
                <ClipboardCopy size={16} />
                {copied ? '已复制' : '复制 Key'}
              </button>
              {error && <Notice message={error} />}
            </div>
          ) : (
            <form className="form-stack" onSubmit={issue}>
              <Field label="应用 ID" hint="同一应用签发新 Key 时沿用原 ID。">
                <input required value={app} onChange={(event) => setApp(event.target.value)} />
              </Field>
              {error && <Notice message={error} />}
              <button className="primary fit" type="submit" disabled={busy}>
                签发
              </button>
            </form>
          )}
        </Drawer>
      )}
      {revoke && (
        <Drawer title="撤销应用凭证" onClose={() => setRevoke(undefined)}>
          <div className="form-stack">
            <p>撤销后，使用此 Key 的请求将失去访问权限。</p>
            <code>{revoke.id ?? revoke.key_id}</code>
            {error && <Notice message={error} />}
            <button className="danger fit" onClick={remove} disabled={busy}>
              确认撤销
            </button>
          </div>
        </Drawer>
      )}
    </>
  )
}
