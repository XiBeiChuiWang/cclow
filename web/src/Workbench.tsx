import { useEffect, useRef, useState } from 'react'
import {
  Activity,
  ArrowUp,
  Bot,
  Download,
  FileText,
  History,
  Paperclip,
  Plus,
  RefreshCw,
  Square,
  User,
  Workflow,
  X,
} from 'lucide-react'
import {
  APIError,
  api,
  dateTime,
  debugPath,
  downloadPath,
  errorText,
  params,
  resources,
  rows,
  runPath,
  streamEvents,
} from './api'
import type { Attachment, Conversation, FileInfo, Message, Run } from './api'
import { terminalStatuses, updatePreview } from './console'
import type { Previews } from './console'
import { Empty, Field, Loading, Notice, PageHeading, Status, useResourceData } from './ui'

type HistoryPage = { items: Message[]; next_cursor?: string; has_more?: boolean }
type PendingFile = FileInfo & { mode: string }
const initialMessages = { items: [] as Message[] }
const makeKey = () =>
  globalThis.crypto?.randomUUID?.() ?? String(Date.now()) + '-' + Math.random().toString(36).slice(2)

export function Workbench({
  tenant,
  preset,
  onRuns,
}: {
  tenant: string
  preset: string
  onRuns: (id: string) => void
}) {
  const [agent, setAgent] = useState(preset)
  const [selected, setSelected] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const histories = useResourceData(
    () =>
      api<Conversation[] | { items: Conversation[] }>(debugPath() + params({ tenant_id: tenant })).then(
        rows,
      ),
    [tenant],
  )
  const agents = useResourceData(() => resources(tenant, 'agent'), [tenant])
  const available = agents.data?.filter((item) => item.enabled) ?? []
  const selectedAgent = agent || available[0]?.id || ''
  const conversation = histories.data?.find((item) => item.conversation_id === selected)
  const activeAgent = conversation?.agent_id || selectedAgent
  async function start() {
    if (!selectedAgent) return
    setBusy(true)
    setError('')
    try {
      const result = await api<Conversation>(
        debugPath(),
        'POST',
        { tenant_id: tenant, agent_id: selectedAgent },
        { 'Idempotency-Key': makeKey() },
      )
      setSelected(result.conversation_id)
      histories.setData([
        result,
        ...(histories.data ?? []).filter((item) => item.conversation_id !== result.conversation_id),
      ])
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <PageHeading
        title="调试工作台"
        description="使用项目中已保存的 Agent 验证对话和工具调用。"
        actions={
          <button className="secondary" onClick={() => onRuns('')}>
            <Activity size={16} />
            运行记录
          </button>
        }
      />
      {error && <Notice message={error} />}
      <div className="workbench">
        <aside className="session-list">
          <header>
            <span>
              <History size={17} />
              调试会话
            </span>
            <button className="icon-btn" title="刷新会话" aria-label="刷新会话" onClick={histories.reload}>
              <RefreshCw size={15} />
            </button>
          </header>
          <div className="session-choice">
            <Field label="Agent">
              <select
                value={selectedAgent}
                onChange={(event) => {
                  setAgent(event.target.value)
                  setSelected('')
                }}
              >
                {!available.length && <option value="">无可用 Agent</option>}
                {agent && !available.some((item) => item.id === agent) && (
                  <option value={agent}>{agent} · 不可用</option>
                )}
                {available.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
              </select>
            </Field>
            <button
              className="primary"
              disabled={busy || !available.some((item) => item.id === selectedAgent)}
              onClick={start}
            >
              <Plus size={17} />
              新建会话
            </button>
          </div>
          {histories.error && <Notice message={histories.error} />}
          {agents.error && <Notice message={agents.error} />}
          {histories.data?.map((item) => (
            <button
              type="button"
              className={`session-row ${selected === item.conversation_id ? 'selected' : ''}`}
              key={item.conversation_id}
              onClick={() => {
                setSelected(item.conversation_id)
                setAgent(item.agent_id)
              }}
            >
              <Bot size={16} />
              <span>
                <strong>
                  {agents.data?.find((candidate) => candidate.id === item.agent_id)?.name || item.agent_id}
                </strong>
                <small>{dateTime(item.created_at)}</small>
              </span>
            </button>
          ))}
          {histories.data?.length === 0 && <p className="session-hint">调试会话会保留在这里。</p>}
        </aside>
        {selected ? (
          <Thread
            key={selected}
            tenant={tenant}
            conversationID={selected}
            agent={agents.data?.find((item) => item.id === activeAgent)?.name || activeAgent}
            onRuns={onRuns}
          />
        ) : (
          <section className="thread no-thread">
            <Empty title="开始调试" description="选择一个 Agent 并新建会话。已有对话可以从会话列表继续。" />
          </section>
        )}
      </div>
    </>
  )
}

function Thread({
  tenant,
  conversationID,
  agent,
  onRuns,
}: {
  tenant: string
  conversationID: string
  agent: string
  onRuns: (id: string) => void
}) {
  const [history, setHistory] = useState<HistoryPage>(initialMessages)
  const [oldMessages, setOldMessages] = useState<Message[]>([])
  const [older, setOlder] = useState<{ next_cursor?: string; has_more?: boolean }>()
  const [previews, setPreviews] = useState<Previews>({})
  const [runs, setRuns] = useState<Record<string, Run>>({})
  const [text, setText] = useState('')
  const [files, setFiles] = useState<PendingFile[]>([])
  const [error, setError] = useState('')
  const [streamState, setStreamState] = useState('connecting')
  const [busy, setBusy] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [loadingOlder, setLoadingOlder] = useState(false)
  const [showCompact, setShowCompact] = useState(false)
  const [focus, setFocus] = useState('')
  const lastOperation = useRef<{ payload: string; key: string } | null>(null)
  const scroll = useRef<HTMLDivElement>(null)
  const path = debugPath(conversationID)
  const query = params({ tenant_id: tenant })
  const documents = useRef<Promise<void> | undefined>(undefined)
  const runIds = useRef(new Set<string>())
  const settled = useRef(new Set<string>())

  useEffect(() => {
    const controller = new AbortController()
    let applied: string | undefined
    let pause: ReturnType<typeof setTimeout> | undefined
    let stopPause: (() => void) | undefined
    const pathQuery = (end: string) => path + end + query
    const loadRun = async (id: string) => {
      const item = await api<Run>(runPath(id) + query)
      if (controller.signal.aborted) return
      setRuns((previous) => ({ ...previous, [id]: item }))
      if (terminalStatuses.includes(item.status)) {
        settled.current.add(id)
        setPreviews((previews) =>
          updatePreview(previews, {
            type: 'run.status_changed',
            data: { run_id: id, status: item.status },
          }),
        )
      }
    }
    let pending = false
    async function refresh() {
      if (documents.current) {
        pending = true
        return documents.current
      }
      documents.current = (async () => {
        do {
          pending = false
          const snapshot = await api<Conversation>(path + query)
          const page = await api<HistoryPage>(
            path +
              '/messages' +
              params({ tenant_id: tenant, limit: 100, through_seq: snapshot.last_message_seq }),
          )
          if (controller.signal.aborted) return
          applied ??= snapshot.event_cursor
          setHistory(page)
          const ids = new Set(page.items.map((item) => item.run_id).filter(Boolean))
          if (snapshot.head_run_id) ids.add(snapshot.head_run_id)
          ids.forEach((id) => runIds.current.add(id))
          const current = [...runIds.current].filter((id) => !settled.current.has(id))
          await Promise.allSettled(current.map(loadRun))
        } while (pending && !controller.signal.aborted)
      })()
      try {
        await documents.current
      } finally {
        documents.current = undefined
      }
    }
    const refreshAfterEvent = () => {
      void refresh().catch((err: unknown) => {
        if (!controller.signal.aborted) setError(errorText(err))
      })
    }
    async function connect() {
      while (!controller.signal.aborted) {
        try {
          await refresh()
          await streamEvents(pathQuery('/events'), applied, controller.signal, (event) => {
            if (event.id) applied = event.id
            if (event.type === 'stream.ready') setStreamState('connected')
            setPreviews((previous) => updatePreview(previous, event))
            if (event.type === 'run.status_changed' || event.type === 'message.committed') {
              if (event.data.run_id) runIds.current.add(String(event.data.run_id))
              refreshAfterEvent()
            }
          })
        } catch (err) {
          if (controller.signal.aborted) return
          if (err instanceof APIError && err.status === 400) applied = undefined
          if (err instanceof APIError && [401, 403, 404].includes(err.status)) {
            setStreamState('closed')
            setError(errorText(err))
            return
          }
          setStreamState('connecting')
        }
        if (controller.signal.aborted) break
        setStreamState('connecting')
        await new Promise<void>((resolve) => {
          stopPause = resolve
          pause = setTimeout(resolve, 1500)
        })
      }
    }
    void connect()
    return () => {
      controller.abort()
      clearTimeout(pause)
      stopPause?.()
    }
  }, [path, query, tenant])
  const previewsText = Object.values(previews)
    .map((item) => item.text)
    .join('')
  useEffect(() => {
    if (scroll.current) scroll.current.scrollTop = scroll.current.scrollHeight
  }, [history.items.at(-1)?.seq, previewsText])
  const liveRuns = Object.values(runs)
    .filter((run) => !terminalStatuses.includes(run.status))
    .sort((a, b) => a.created_at.localeCompare(b.created_at))
  const currentRun = liveRuns[0]
  const artifacts = Object.values(runs)
    .flatMap((item) => item.files ?? [])
    .filter((item) => item.kind !== 'input')

  async function upload(incoming: FileList | null) {
    if (!incoming?.length) return
    setUploading(true)
    setError('')
    for (const file of Array.from(incoming)) {
      const body = new FormData()
      body.set('file', file)
      try {
        const result = await api<FileInfo>(path + '/files' + query, 'POST', body)
        const mode =
          result.mime?.startsWith('image/') || result.mime === 'application/pdf' ? 'model' : 'workspace'
        setFiles((previous) => [...previous, { ...result, mode }])
      } catch (err) {
        setError(errorText(err))
      }
    }
    setUploading(false)
  }

  async function action(compact = false) {
    if (busy || uploading || (!compact && !text.trim() && files.length === 0)) return
    const input = {
      text,
      attachments: files.map<Attachment>((file) => ({ file_id: file.id, mode: file.mode })),
    }
    const data = compact ? { tenant_id: tenant, focus } : { tenant_id: tenant, input }
    const payload = JSON.stringify(data)
    if (lastOperation.current?.payload !== payload) lastOperation.current = { payload, key: makeKey() }
    setBusy(true)
    setError('')
    try {
      const queued = await api<Pick<Run, 'run_id' | 'status' | 'conversation_id'>>(
        path + (compact ? '/compact' : '/runs'),
        'POST',
        data,
        { 'Idempotency-Key': lastOperation.current.key },
      )
      runIds.current.add(queued.run_id)
      const run: Run = {
        ...queued,
        agent_id: '',
        input,
        kind: compact ? 'compaction' : 'chat',
        cancel_requested: false,
        created_at: new Date().toISOString(),
      }
      setRuns((previous) => (previous[run.run_id] ? previous : { ...previous, [run.run_id]: run }))
      if (compact) {
        setShowCompact(false)
        setFocus('')
      } else {
        setText('')
        setFiles([])
      }
      lastOperation.current = null
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  async function cancel(run: Run) {
    setError('')
    try {
      const next = await api<Run>(runPath(run.run_id) + '/cancel', 'POST', { tenant_id: tenant })
      setRuns((previous) => ({ ...previous, [next.run_id]: next }))
    } catch (err) {
      setError(errorText(err))
    }
  }

  async function loadOlder() {
    const page = older ?? history
    if (!page.next_cursor) return
    setLoadingOlder(true)
    try {
      const result = await api<HistoryPage>(
        path + '/messages' + params({ tenant_id: tenant, limit: 100, cursor: page.next_cursor }),
      )
      setOlder(result)
      setOldMessages((previous) => [...result.items, ...previous])
    } catch (err) {
      setError(errorText(err))
    } finally {
      setLoadingOlder(false)
    }
  }

  const messages = [
    ...new Map([...oldMessages, ...history.items].map((message) => [message.message_id, message])).values(),
  ].sort((a, b) => a.seq - b.seq)
  return (
    <section className="thread">
      <header className="thread-heading">
        <div className="thread-label">
          <span className="card-icon violet">
            <Bot size={18} />
          </span>
          <div>
            <strong>{agent || '调试会话'}</strong>
            <small>
              {streamState === 'connected'
                ? '流已连接'
                : streamState === 'closed'
                  ? '流已关闭'
                  : '正在连接'}
            </small>
          </div>
        </div>
        <div className="actions">
          <button className="text-button" onClick={() => setShowCompact(!showCompact)}>
            <Workflow size={15} />
            压缩上下文
          </button>
        </div>
      </header>
      {showCompact && (
        <form
          className="compact-form"
          onSubmit={(event) => {
            event.preventDefault()
            void action(true)
          }}
        >
          <Field label="摘要重点（可选）">
            <input value={focus} onChange={(event) => setFocus(event.target.value)} />
          </Field>
          <button className="secondary" type="submit" disabled={busy}>
            提交压缩任务
          </button>
        </form>
      )}
      {error && <Notice message={error} />}
      <div className="transcript" ref={scroll} role="log" aria-label="对话消息">
        {streamState === 'connecting' && !messages.length && <Loading />}
        {streamState === 'connected' && !messages.length && !currentRun && (
          <Empty title="会话已就绪" description="发送消息开始试跑，也可以附上图片或 PDF。" />
        )}
        {(older ?? history).has_more && (
          <button className="text-button load-history" disabled={loadingOlder} onClick={loadOlder}>
            {loadingOlder ? '正在读取…' : '加载更早的消息'}
          </button>
        )}
        {messages.map((message) => (
          <MessageBubble
            key={message.message_id}
            message={message}
            tenant={tenant}
            conversation={conversationID}
          />
        ))}
        {Object.entries(previews)
          .filter(([, draft]) => draft.text)
          .map(([id, draft]) => (
            <MessageBubble
              key={id + '-preview'}
              message={{
                message_id: '',
                run_id: id,
                seq: 0,
                role: 'assistant',
                text: draft.text,
                created_at: '',
              }}
              tenant={tenant}
              conversation={conversationID}
              pending
            />
          ))}
        {artifacts.length > 0 && (
          <div className="files">
            <strong>产物</strong>
            {artifacts.map((file) => (
              <a key={file.id} className="tag" href={downloadPath(file.id, tenant, conversationID)}>
                <Download size={15} />
                {file.name}
              </a>
            ))}
          </div>
        )}
      </div>
      {currentRun && (
        <div className="workbench-run">
          <Status value={currentRun.status} />
          <small>
            {liveRuns.length > 1
              ? `${liveRuns.length} 个未结任务`
              : currentRun.cancel_requested
                ? '已请求取消'
                : ''}
          </small>
          <button className="text-button" onClick={() => onRuns(currentRun.run_id)}>
            查看运行
          </button>
          {currentRun.status !== 'needs_attention' && !currentRun.cancel_requested && (
            <button className="text-button" onClick={() => void cancel(currentRun)}>
              <Square size={14} />
              取消任务
            </button>
          )}
        </div>
      )}
      {files.length > 0 && (
        <div className="files pending-files">
          {files.map((file) => (
            <div className="tag" key={file.id}>
              <FileText size={14} />
              <span>{file.name}</span>
              <select
                aria-label={file.name + ' 的用途'}
                value={file.mode}
                onChange={(event) =>
                  setFiles((previous) =>
                    previous.map((item) =>
                      item.id === file.id ? { ...item, mode: event.target.value } : item,
                    ),
                  )
                }
              >
                <option value="workspace">工作区</option>
                <option value="model">模型输入</option>
                <option value="both">同时使用</option>
              </select>
              <button
                className="icon-btn"
                type="button"
                aria-label={'移除 ' + file.name}
                onClick={() => setFiles((previous) => previous.filter((item) => item.id !== file.id))}
              >
                <X size={14} />
              </button>
            </div>
          ))}
        </div>
      )}
      <form
        className="composer"
        onSubmit={(event) => {
          event.preventDefault()
          void action()
        }}
      >
        <textarea
          aria-label="消息"
          placeholder="输入消息…"
          rows={2}
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
              event.preventDefault()
              void action()
            }
          }}
        />
        <div className="composer-controls">
          <label className="icon-btn upload-btn" title="上传附件">
            <Paperclip size={18} />
            <input
              type="file"
              multiple
              aria-label="上传附件"
              disabled={uploading}
              onChange={(event) => {
                void upload(event.target.files)
                event.target.value = ''
              }}
            />
          </label>
          {uploading && <small>正在上传…</small>}
          <button
            type="submit"
            className="primary send-button"
            aria-label="发送消息"
            disabled={busy || uploading || (!text.trim() && !files.length)}
          >
            <ArrowUp size={19} />
          </button>
        </div>
      </form>
    </section>
  )
}

function MessageBubble({
  message,
  tenant,
  conversation,
  pending = false,
}: {
  message: Message
  tenant: string
  conversation: string
  pending?: boolean
}) {
  if (message.role === 'tool')
    return (
      <details className="tool-message">
        <summary>工具结果 · {message.tool_id || '调用详情'}</summary>
        <pre className="payload">{message.text}</pre>
      </details>
    )
  const user = message.role === 'user'
  return (
    <article className={`message ${user ? 'user' : 'assistant'}`}>
      <span className={`message-icon ${user ? 'blue' : 'violet'}`}>
        {user ? <User size={16} /> : <Bot size={17} />}
      </span>
      <div className="message-content">
        <header>
          <strong>{user ? '你' : 'Agent'}</strong>
          {pending ? <small>生成中…</small> : <small>{dateTime(message.created_at)}</small>}
        </header>
        {message.text && <div className="message-text">{message.text}</div>}
        {message.attachments?.map((item) => (
          <a className="tag" key={item.file_id} href={downloadPath(item.file_id, tenant, conversation)}>
            <Download size={14} />
            附件
          </a>
        ))}
        {message.tools?.map((item) => (
          <details className="tool-message" key={item.id}>
            <summary>{item.name}</summary>
            <pre className="payload">{JSON.stringify(item.arguments, null, 2)}</pre>
          </details>
        ))}
      </div>
    </article>
  )
}
