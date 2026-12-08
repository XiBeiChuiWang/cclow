import { useState } from 'react'
import { ArrowLeft, RefreshCw } from 'lucide-react'
import { api, dateTime, errorText, params, runConversationPath } from './api'
import type { HistoryPage, RunConversation, RunRecord } from './api'
import { MessageBubble } from './MessageBubble'
import { RunStopButton } from './RunStopButton'
import { Empty, Loading, Notice, PageHeading, Status, statuses, useResourceData } from './ui'

const pageSize = 30
const conversationTypes: Record<string, string> = {
  feishu_private: '飞书私聊',
  feishu_group: '飞书群聊',
  feishu_topic: '飞书群话题',
  feishu: '飞书会话',
  debug: '调试会话',
  api: 'API 会话',
  scheduled: '定时任务',
}
const runStatuses = ['needs_attention', 'queued', 'running', 'succeeded', 'failed', 'canceled']
type Page<T> = { items: T[]; has_more: boolean }
export type ConversationListFilter = { status: string; page: number }

function preview(item: RunRecord) {
  return item.preview.trim() || (item.kind === 'compaction' ? '压缩上下文' : '无文本输入')
}

function Pagination({
  page,
  hasMore,
  onPage,
}: {
  page: number
  hasMore: boolean
  onPage: (page: number) => void
}) {
  if (!page && !hasMore) return null
  return (
    <nav className="record-pages" aria-label="翻页">
      <button className="secondary" disabled={!page} onClick={() => onPage(page - 1)}>上一页</button>
      <small>第 {page + 1} 页</small>
      <button className="secondary" disabled={!hasMore} onClick={() => onPage(page + 1)}>下一页</button>
    </nav>
  )
}

export function RunConversationList({
  tenant,
  revision,
  filter,
  onFilter,
  onSelect,
}: {
  tenant: string
  revision: number
  filter: ConversationListFilter
  onFilter: (filter: ConversationListFilter) => void
  onSelect: (id: string) => void
}) {
  const [stopError, setStopError] = useState('')
  const list = useResourceData(
    () => api<Page<RunConversation>>(runConversationPath() + params({
      tenant_id: tenant, status: filter.status, limit: pageSize, offset: filter.page * pageSize,
    })),
    [tenant, filter.status, filter.page, revision],
  )
  return (
    <>
      <PageHeading title="运行记录" actions={
        <button className="secondary" onClick={list.reload}><RefreshCw size={16} />刷新</button>
      } />
      <div className="filters">
        <label>
          当前任务状态
          <select value={filter.status} onChange={(event) => onFilter({ status: event.target.value, page: 0 })}>
            <option value="">全部</option>
            {runStatuses.map((status) => <option key={status} value={status}>{statuses[status]}</option>)}
          </select>
        </label>
      </div>
      {list.error && <Notice message={list.error} />}
      {stopError && <Notice message={stopError} />}
      {!list.data && !list.error && <Loading />}
      {list.data && (
        <section className="surface">
          {list.data.items.length ? (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr><th>会话</th><th>类型</th><th>Agent</th><th>当前状态</th><th>最近提交</th><th>操作</th></tr>
                </thead>
                <tbody>
                  {list.data.items.map((item) => (
                    <tr key={item.conversation_id}>
                      <td>
                        <button className="text-button record-title" onClick={() => onSelect(item.conversation_id)}>
                          <strong className="truncate">{preview(item.latest_run)}</strong>
                        </button>
                        <small className="table-detail"><code>{item.conversation_id}</code></small>
                      </td>
                      <td><span className="tag">{conversationTypes[item.type] || '会话'}</span></td>
                      <td>{item.agent_id}</td>
                      <td><Status value={item.status} /></td>
                      <td>{dateTime(item.latest_run.created_at)}</td>
                      <td>
                        <RunStopButton
                          run={{ run_id: item.current_run_id, status: item.status, cancel_requested: item.cancel_requested }}
                          tenant={tenant}
                          onChanged={list.reload}
                          onError={setStopError}
                        />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty title="暂无会话记录" description={filter.status ? '没有符合当前状态的会话。' : undefined} />
          )}
          <Pagination page={filter.page} hasMore={list.data.has_more} onPage={(page) => onFilter({ ...filter, page })} />
        </section>
      )}
    </>
  )
}

export function RunConversationDetail({
  tenant,
  id,
  revision,
  onBack,
  onRun,
}: {
  tenant: string
  id: string
  revision: number
  onBack: () => void
  onRun: (id: string) => void
}) {
  const [tab, setTab] = useState<'messages' | 'runs'>('messages')
  const [refresh, setRefresh] = useState(0)
  const [stopError, setStopError] = useState('')
  const path = runConversationPath(id)
  const detail = useResourceData(
    () => api<RunConversation>(path + params({ tenant_id: tenant })),
    [tenant, id, revision, refresh],
  )
  const item = detail.data
  return (
    <>
      <PageHeading
        title="会话详情"
        actions={
          <>
            <button className="secondary" onClick={onBack}><ArrowLeft size={16} />返回会话列表</button>
            <button className="secondary" onClick={() => setRefresh((value) => value + 1)}><RefreshCw size={16} />刷新</button>
          </>
        }
      />
      {detail.error && <Notice message={detail.error} />}
      {stopError && <Notice message={stopError} />}
      {!item && !detail.error && <Loading />}
      {item && (
        <>
          <div className="record-meta">
            <span className="tag">{conversationTypes[item.type] || '会话'}</span>
            <span>Agent · {item.agent_id}</span>
            <Status value={item.status} />
            <code>{id}</code>
            <button className="text-button" onClick={() => onRun(item.current_run_id)}>
              {item.queue_depth ? '查看当前任务' : '查看最近任务'}
            </button>
            <RunStopButton
              run={{ run_id: item.current_run_id, status: item.status, cancel_requested: item.cancel_requested }}
              tenant={tenant}
              onChanged={detail.reload}
              onError={setStopError}
            />
          </div>
          <div className="tabs">
            <button className={tab === 'messages' ? 'selected' : ''} aria-pressed={tab === 'messages'} onClick={() => setTab('messages')}>
              对话消息
            </button>
            <button className={tab === 'runs' ? 'selected' : ''} aria-pressed={tab === 'runs'} onClick={() => setTab('runs')}>
              任务列表
            </button>
          </div>
          {tab === 'messages' ? (
            <ConversationMessages key={refresh} tenant={tenant} id={id} path={path} onRun={onRun} />
          ) : (
            <ConversationRuns tenant={tenant} path={path} onRun={onRun} />
          )}
        </>
      )}
    </>
  )
}

function ConversationMessages({
  tenant,
  id,
  path,
  onRun,
}: {
  tenant: string
  id: string
  path: string
  onRun: (id: string) => void
}) {
  const history = useResourceData(
    () => api<HistoryPage>(path + '/messages' + params({ tenant_id: tenant, limit: 100 })),
    [tenant, path],
  )
  const [older, setOlder] = useState<HistoryPage>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const cursor = (older ?? history.data)?.next_cursor
  const visible = [...(older?.items ?? []), ...(history.data?.items ?? [])].filter((item) =>
    (item.role === 'user' || item.role === 'assistant') && (item.text.trim() || item.attachments?.length),
  )
  async function loadOlder() {
    if (!cursor || loading) return
    setLoading(true)
    setError('')
    try {
      const page = await api<HistoryPage>(path + '/messages' + params({ tenant_id: tenant, limit: 100, cursor }))
      setOlder({ ...page, items: [...page.items, ...(older?.items ?? [])] })
    } catch (err) {
      setError(errorText(err))
    } finally {
      setLoading(false)
    }
  }
  if (history.error) return <Notice message={history.error} />
  if (!history.data) return <Loading />
  return (
    <section className="surface record-transcript" aria-label="对话消息">
      {error && <Notice message={error} />}
      {cursor && (
        <button className="text-button load-history" disabled={loading} onClick={() => void loadOlder()}>
          {loading ? '正在读取…' : '加载更早的消息'}
        </button>
      )}
      {visible.map((message) => (
        <MessageBubble
          key={message.message_id}
          message={message}
          tenant={tenant}
          conversation={id}
          userLabel="用户"
          action={message.role === 'user' && message.run_id && (
            <button className="text-button" onClick={() => onRun(message.run_id)}>运行详情</button>
          )}
        />
      ))}
      {!visible.length && <Empty title="暂无对话消息" />}
    </section>
  )
}

function ConversationRuns({ tenant, path, onRun }: { tenant: string; path: string; onRun: (id: string) => void }) {
  const [page, setPage] = useState(0)
  const [stopError, setStopError] = useState('')
  const runs = useResourceData(
    () => api<Page<RunRecord>>(path + '/runs' + params({ tenant_id: tenant, limit: pageSize, offset: page * pageSize })),
    [tenant, path, page],
  )
  if (runs.error) return <Notice message={runs.error} />
  if (!runs.data) return <Loading />
  return (
    <section className="surface">
      {stopError && <Notice message={stopError} />}
      <div className="table-wrap">
        <table>
          <thead><tr><th>任务</th><th>状态</th><th>提交时间</th><th>操作</th></tr></thead>
          <tbody>
            {runs.data.items.map((run) => (
              <tr key={run.run_id}>
                <td>
                  <button className="text-button record-title" onClick={() => onRun(run.run_id)}>
                    <strong className="truncate">{preview(run)}</strong>
                  </button>
                  <small className="table-detail"><code>{run.run_id}</code></small>
                </td>
                <td><Status value={run.status} /></td>
                <td>{dateTime(run.created_at)}</td>
                <td><RunStopButton run={run} tenant={tenant} onChanged={runs.reload} onError={setStopError} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <Pagination page={page} hasMore={runs.data.has_more} onPage={setPage} />
    </section>
  )
}
