import { decodeEventFrames, extractEvent } from './console'
import type { JSONRecord, StreamEvent } from './console'

export type Kind = 'tenant' | 'agent' | 'model' | 'cli' | 'skill' | 'account' | 'mcp' | 'feishu' | 'secret'

export type Resource = {
  tenant_id: string
  kind: Kind
  id: string
  name: string
  enabled: boolean
  version: number
  data: JSONRecord
}
export type Ref = { scope: 'platform' | 'project'; id: string }
export type GitHubSkillSource = {
  repository: string
  ref?: string
  directory?: string
  commit: string
}
export type Attachment = { file_id: string; mode?: string }
export type FileInfo = { id: string; name: string; size: number; mime: string; kind: string }
export type Call = { id: string; name: string; state: string; arguments: unknown; result?: string }
export type Message = {
  message_id: string
  run_id: string
  seq: number
  role: string
  text: string
  created_at: string
  attachments?: Attachment[]
  tool_id?: string
  tools?: Call[]
}
export type Conversation = {
  conversation_id: string
  agent_id: string
  created_at: string
  head_run_id?: string
  last_message_seq: number
  queue_depth: number
  event_cursor?: string
}
export type Run = {
  run_id: string
  agent_id: string
  conversation_id: string
  status: string
  kind: string
  created_at: string
  started_at?: string
  ended_at?: string
  input: { text: string; attachments?: Attachment[] }
  cancel_requested: boolean
  error?: string | { code?: string; message?: string }
  error_code?: string
  result?: Message
  tools?: Call[]
  files?: FileInfo[]
  compactions?: number
  model_attempts?: {
    attempt_id: string
    model: string
    state: string
    purpose: string
    agent_version: number
    model_version: number
    started_at: string
  }[]
}
export type APIKey = {
  id?: string
  key_id?: string
  application_id: string
  enabled?: boolean
  created_at?: string
}
export type FeishuStatus = {
  connected: boolean
  last_event_at?: string
  last_error?: string
  delivery_state?: string
  auth_link_state?: 'sent' | 'failed'
}

export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

let csrfToken = ''

export function setCSRF(value: string) {
  csrfToken = value
}

export function params(values: Record<string, string | number | undefined>) {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(values)) {
    if (value !== undefined) query.set(key, String(value))
  }
  const serialized = query.toString()
  return serialized ? '?' + serialized : ''
}

export const admin = '/admin/v1'
export const debugPath = (id = '') => '/debug/conversations' + (id ? '/' + encodeURIComponent(id) : '')
export const runPath = (id = '') => '/runs' + (id ? '/' + encodeURIComponent(id) : '')

export async function api<T>(
  path: string,
  method = 'GET',
  data?: unknown,
  headers?: HeadersInit,
): Promise<T> {
  const requestHeaders = new Headers(headers)
  if (method !== 'GET' && csrfToken) requestHeaders.set('X-CSRF-Token', csrfToken)
  const form = data instanceof FormData
  if (data !== undefined && !form) requestHeaders.set('Content-Type', 'application/json')
  const response = await fetch(admin + path, {
    method,
    headers: requestHeaders,
    credentials: 'same-origin',
    body: data === undefined ? undefined : form ? data : JSON.stringify(data),
  })
  if (!response.ok) {
    if (response.status === 401 && path !== '/session') {
      window.dispatchEvent(new Event('cclow-session-expired'))
    }
    const body = (await response.json().catch(() => ({}))) as JSONRecord
    throw new APIError(response.status, String(body.message ?? body.error ?? response.statusText))
  }
  if (response.status === 204 || !response.headers.get('Content-Type')?.includes('json'))
    return undefined as T
  return (await response.json()) as T
}

export function previewGitHubSkill(tenant: string, input: Omit<GitHubSkillSource, 'commit'>) {
  return api<JSONRecord & { source: GitHubSkillSource }>(
    '/skills/preview-github' + params({ tenant_id: tenant || undefined }),
    'POST',
    input,
  )
}

export function rows<T>(response: T[] | { items?: T[] } | null | undefined): T[] {
  return Array.isArray(response) ? response : (response?.items ?? [])
}

export const resources = async (tenant_id: string, kind: Kind) =>
  rows(await api<Resource[] | { items: Resource[] }>('/resources' + params({ tenant_id, kind })))

export type ResourceCredentials = { value?: string; env?: Record<string, string>; remove_env?: string[] }

export const saveResource = (resource: Resource, credentials?: ResourceCredentials) =>
  api<Resource>('/resources', 'POST', credentials ? { ...resource, credentials } : resource)
export const deleteResource = ({ tenant_id, kind, id, version }: Resource) =>
  api<void>('/resources', 'DELETE', { tenant_id, kind, id, version })
export const checkResource = (resource: Resource) =>
  api<JSONRecord>('/check', 'POST', { tenant_id: resource.tenant_id, kind: resource.kind, id: resource.id })
export const downloadPath = (file: string, tenant: string, conversation: string) =>
  admin +
  '/files/' +
  encodeURIComponent(file) +
  '/content' +
  params({ tenant_id: tenant, conversation_id: conversation })

export async function streamEvents(
  path: string,
  cursor: string | undefined,
  signal: AbortSignal,
  receive: (event: StreamEvent) => void,
) {
  const response = await fetch(admin + path, {
    signal,
    headers: cursor ? { 'Last-Event-ID': cursor } : undefined,
  })
  if (!response.ok) throw new APIError(response.status, response.statusText)
  if (!response.body) throw new Error('浏览器未提供流式响应')
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  try {
    while (!signal.aborted) {
      const { value, done } = await reader.read()
      if (done) break
      const { frames, pending } = decodeEventFrames(buffer + decoder.decode(value, { stream: true }))
      buffer = pending
      for (const frame of frames) {
        const event = extractEvent(frame)
        if (event) receive(event)
      }
    }
  } finally {
    reader.releaseLock()
  }
}

export function errorText(error: unknown) {
  return error instanceof Error && error.message ? error.message : '操作未完成，请重试'
}

export function dateTime(value?: string) {
  return value
    ? new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' }).format(new Date(value))
    : '—'
}
