import { cloneElement, isValidElement, useEffect, useId, useRef, useState } from 'react'
import type { AriaAttributes, ReactNode } from 'react'
import { ArrowUpRight, CircleAlert, Inbox, LoaderCircle, X } from 'lucide-react'
import { errorText } from './api'
import type { Kind, Ref, Resource } from './api'

export const kindNames: Record<Kind, string> = {
  tenant: '项目',
  agent: 'Agent',
  model: '模型',
  cli: 'CLI',
  skill: 'Skill',
  mcp: 'MCP',
  account: 'CLI 账号',
  secret: '密钥',
  feishu: '飞书机器人',
}

export const statuses: Record<string, string> = {
  queued: '排队中',
  running: '运行中',
  succeeded: '成功',
  failed: '失败',
  canceled: '已取消',
  needs_attention: '待人工确认',
  unknown: '结果未知',
  started: '已启动',
  permitted: '已授权',
  pending: '待处理',
  skipped: '已跳过',
  enabled: '已启用',
  disabled: '已停用',
  connected: '已连接',
  disconnected: '未连接',
  sent: '已送达',
  sending: '发送中',
  retry: '等待重试',
  ready: '已就绪',
  active: '有效',
  refreshable: '可刷新',
  expired: '已过期',
  revoked: '已撤销',
  unavailable: '不可用',
}
export function Status({ value }: { value: string }) {
  const tone = ['succeeded', 'enabled', 'connected', 'sent', 'ready', 'active'].includes(value)
    ? 'green'
    : ['needs_attention', 'unknown', 'retry', 'queued', 'refreshable', 'expired'].includes(value)
      ? 'amber'
      : value === 'failed'
        ? 'red'
        : value === 'running'
          ? 'blue'
          : 'muted'
  return (
    <span className={`status ${tone}`}>
      <i />
      {statuses[value] || value || '—'}
    </span>
  )
}

export function Loading() {
  return (
    <div className="loading">
      <LoaderCircle size={18} className="spin" />
      正在读取…
    </div>
  )
}
export function Notice({ message, success = false }: { message: string; success?: boolean }) {
  return (
    <div className={`notice ${success ? 'positive' : ''}`} role={success ? 'status' : 'alert'}>
      <CircleAlert size={16} />
      {message}
    </div>
  )
}
export function Empty({
  title,
  description,
  action,
}: {
  title: string
  description?: string
  action?: ReactNode
}) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Inbox size={23} />
      </span>
      <h3>{title}</h3>
      {description && <p>{description}</p>}
      {action}
    </div>
  )
}
export function PageHeading({
  title,
  description,
  actions,
}: {
  title: string
  description?: string
  actions?: ReactNode
}) {
  return (
    <header className="page-heading">
      <div>
        <h1>{title}</h1>
        {description && <p>{description}</p>}
      </div>
      {actions && <div className="actions">{actions}</div>}
    </header>
  )
}
export function LinkButton({ children, onClick }: { children: ReactNode; onClick: () => void }) {
  return (
    <button type="button" className="text-button" onClick={onClick}>
      {children}
      <ArrowUpRight size={14} />
    </button>
  )
}
export function Field({
  label,
  hint,
  children,
  wide = false,
}: {
  label: string
  hint?: string
  children: ReactNode
  wide?: boolean
}) {
  const id = useId()
  const input = isValidElement<AriaAttributes>(children)
    ? cloneElement(children, { 'aria-labelledby': id, 'aria-describedby': hint ? id + '-hint' : undefined })
    : children
  return (
    <label className={`field ${wide ? 'wide' : ''}`}>
      <span id={id}>{label}</span>
      {input}
      {hint && <small id={id + '-hint'}>{hint}</small>}
    </label>
  )
}
export function Toggle({
  label,
  checked,
  set,
  hint,
}: {
  label: string
  checked: boolean
  set: (value: boolean) => void
  hint?: string
}) {
  return (
    <label className="toggle">
      <input type="checkbox" checked={checked} onChange={(event) => set(event.target.checked)} />
      <span>
        {label}
        {hint && <small>{hint}</small>}
      </span>
    </label>
  )
}
export function Panel({
  title,
  detail,
  children,
}: {
  title: string
  detail?: string
  children: ReactNode
}) {
  return (
    <section className="panel">
      <header>
        <h2>{title}</h2>
        {detail && <p>{detail}</p>}
      </header>
      <div className="panel-content">{children}</div>
    </section>
  )
}
export function Drawer({
  title,
  onClose,
  children,
}: {
  title: string
  onClose: () => void
  children: ReactNode
}) {
  const dialog = useRef<HTMLElement>(null)
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    const previous = document.activeElement
    dialog.current?.focus()
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') close.current()
      if (event.key !== 'Tab') return
      const options = dialog.current?.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href]',
      )
      if (!options?.length) return
      const edge = event.shiftKey ? options[0] : options[options.length - 1]
      if (document.activeElement === edge || document.activeElement === dialog.current) {
        event.preventDefault()
        const next = event.shiftKey ? options[options.length - 1] : options[0]
        next.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('keydown', onKey)
      if (previous instanceof HTMLElement && previous.isConnected) previous.focus()
    }
  }, [])
  return (
    <div className="overlay" onClick={onClose}>
      <section
        ref={dialog}
        tabIndex={-1}
        className="drawer"
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(event) => event.stopPropagation()}
      >
        <header>
          <h2>{title}</h2>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
            <X size={19} />
          </button>
        </header>
        <div className="drawer-body">{children}</div>
      </section>
    </div>
  )
}
export const refKey = (resource: Resource) => (resource.tenant_id ? 'project:' : 'platform:') + resource.id
export const keyForRef = (ref?: Ref) =>
  ref && (ref.scope === 'platform' || ref.scope === 'project')
    ? `${ref.scope}:${ref.id}`
    : ''
export function parseRef(value: string): Ref {
  const [scope, ...id] = value.split(':')
  return { scope: scope === 'platform' ? 'platform' : 'project', id: id.join(':') }
}
export function RefSelect({
  value,
  onChange,
  options,
  optional = false,
  placeholder,
  ...label
}: {
  value: string
  onChange: (value: string) => void
  options: Resource[]
  optional?: boolean
  placeholder?: string
} & AriaAttributes) {
  return (
    <select
      {...label}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      required={!optional}
    >
      <option value="">{placeholder || '请选择'}</option>
      {value && !options.some((item) => refKey(item) === value) && (
        <option value={value}>{parseRef(value).id} · 不可用</option>
      )}
      {options.map((resource) => (
        <option key={refKey(resource)} value={refKey(resource)}>
          {resource.name || resource.id} · {resource.tenant_id ? '项目' : '公共'}
          {!resource.enabled ? ' · 已停用' : ''}
        </option>
      ))}
    </select>
  )
}

export function useResourceData<T>(load: () => Promise<T>, dependencies: readonly unknown[]) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState('')
  const [revision, setRevision] = useState(0)
  useEffect(() => {
    let current = true
    setData(undefined)
    setError('')
    load()
      .then((value) => {
        if (current) setData(value)
      })
      .catch((err: unknown) => {
        if (current) setError(errorText(err))
      })
    return () => {
      current = false
    }
  }, [...dependencies, revision])
  return { data, setData, error, reload: () => setRevision((value) => value + 1) }
}
