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
export type HistoryPage = { items: Message[]; next_cursor?: string; has_more?: boolean }
export type RunRecord = {
  run_id: string
  kind: string
  status: string
  cancel_requested: boolean
  preview: string
  created_at: string
}
export type RunConversation = {
  conversation_id: string
  agent_id: string
  type: string
  status: string
  current_run_id: string
  cancel_requested: boolean
  queue_depth: number
  latest_run: RunRecord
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
  version?: number
  kind: string
  created_at: string
  started_at?: string
  ended_at?: string
  input: { text: string; attachments?: Attachment[] }
  cancel_requested: boolean
  error?: string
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
  id: string
  application_id: string
  created_at: string
}
export type ProjectIdentity = {
  source: 'feishu' | 'api'
  issuer: string
  subject: string
  application: string
}
export type ProjectUser = {
  id: string
  tenant_id: string
  display_name?: string
  enabled: boolean
  created_at: string
  last_seen_at: string
  identities: ProjectIdentity[]
}
export type UserAuthorization = {
  id: string
  provider: string
  status: 'active' | 'expired' | 'refreshable' | 'revoked' | 'unavailable'
  authorized_at?: string
  metadata?: {
    provider_account_id: string
    login?: string
    display_name?: string
    issuer?: string
    scopes?: string[]
    expires_at?: string
    refresh_expires_at?: string
  }
}
export type FeishuStatus = {
  connected: boolean
  last_event_at?: string
  last_error?: string
  delivery_state?: string
  auth_link_state?: 'sent' | 'failed'
}
export type ScheduleDelivery = {
  binding_id: string
  recipient_type: 'chat_id' | 'open_id'
  recipient_id: string
  notify_on_failure?: boolean
}
export type ScheduleInput = {
  id?: string
  version?: number
  tenant_id: string
  agent_id: string
  name: string
  instructions: string
  cron: string
  timezone: string
  enabled: boolean
  delivery?: ScheduleDelivery
}
export type ScheduleCreator =
  | { admin_created: true; created_by: string }
  | { admin_created: false; creator_user_id: string }

export type Schedule = ScheduleInput & ScheduleCreator & {
  id: string
  version: number
  next_fire_at?: string
  personal?: boolean
  pause_reason?: string
}
export type ScheduleFiring = {
  id: string
  schedule_id: string
  scheduled_at: string
  trigger: 'scheduled' | 'manual'
  status: 'queued' | 'skipped'
  reason?: string
  run_id?: string
  run_status?: string
  delivery_id?: string
  delivery_state?: string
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
export const runConversationPath = (id = '') =>
  '/run-conversations' + (id ? '/' + encodeURIComponent(id) : '')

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
    throw new APIError(response.status, String(body.message ?? response.statusText))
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

export async function listItems<T>(path: string): Promise<T[]> {
  const response = await api<{ items: T[] }>(path)
  if (!Array.isArray(response?.items)) throw new Error('列表响应格式不正确')
  return response.items
}

export const resources = (tenant_id: string, kind: Kind) =>
  listItems<Resource>('/resources' + params({ tenant_id, kind }))

const userPath = (id: string) => '/users/' + encodeURIComponent(id)
export const listProjectUsers = (tenant_id: string) =>
  listItems<ProjectUser>('/users' + params({ tenant_id }))
export const setProjectUserEnabled = (tenant_id: string, id: string, enabled: boolean) =>
  api<ProjectUser>(userPath(id) + params({ tenant_id }), 'PUT', { enabled })
export const listUserAuthorizations = (tenant_id: string, id: string) =>
  listItems<UserAuthorization>(userPath(id) + '/authorizations' + params({ tenant_id }))
export const revokeUserAuthorization = (tenant_id: string, id: string, authorizationID: string) =>
  api<void>(userPath(id) + '/authorizations/' + encodeURIComponent(authorizationID) + '/revoke' + params({ tenant_id }), 'POST')

const schedulePath = (id: string) => '/schedules/' + encodeURIComponent(id)
export const listSchedules = (tenant_id: string) =>
  listItems<Schedule>('/schedules' + params({ tenant_id }))
export const saveSchedule = ({
  id,
  version,
  tenant_id,
  agent_id,
  name,
  instructions,
  cron,
  timezone,
  enabled,
  delivery,
}: ScheduleInput) =>
  api<Schedule>('/schedules', 'POST', {
    id, version, tenant_id, agent_id, name, instructions, cron, timezone, enabled, delivery,
  })
export const deleteSchedule = (tenant_id: string, id: string, version: number) =>
  api<void>(schedulePath(id) + params({ tenant_id }), 'DELETE', { version })
export const previewSchedule = (cron: string, timezone: string) =>
  api<{ times: string[] }>('/schedules/preview', 'POST', { cron, timezone })
export const listScheduleFirings = (tenant_id: string, id: string) =>
  listItems<ScheduleFiring>(schedulePath(id) + '/firings' + params({ tenant_id }))
export const runSchedule = (tenant_id: string, id: string, key: string) =>
  api<ScheduleFiring>(schedulePath(id) + '/run' + params({ tenant_id }), 'POST', undefined, {
    'Idempotency-Key': key,
  })
export const retryDelivery = (tenant_id: string, id: string) =>
  api('/deliveries/' + encodeURIComponent(id) + '/retry', 'POST', { tenant_id })
export const makeKey = () =>
  globalThis.crypto?.randomUUID?.() ?? String(Date.now()) + '-' + Math.random().toString(36).slice(2)

export type ResourceCredentials = { value?: string; env?: Record<string, string>; remove_env?: string[] }

export const saveResource = (resource: Resource, credentials?: ResourceCredentials) =>
  api<Resource>('/resources', 'POST', credentials ? { ...resource, credentials } : resource)
export const deleteResource = ({ tenant_id, kind, id, version }: Resource) =>
  api<void>('/resources', 'DELETE', { tenant_id, kind, id, version })
export const checkResource = (resource: Resource) =>
  api<JSONRecord>('/check', 'POST', { tenant_id: resource.tenant_id, kind: resource.kind, id: resource.id })
export type ModelProbe = {
  ok: boolean
  elapsed_ms: number
  code?: string
  message?: string
  http_status?: number
}

export function testModelConnectivity(resource: Resource, draftKey?: string) {
  const { tenant_id, id, version, data } = resource
  const config = draftKey === undefined ? undefined : {
    provider: data.provider,
    protocol: data.protocol,
    endpoint: data.endpoint,
    model: data.model,
  }
  return api<ModelProbe>('/models/test', 'POST', {
    tenant_id, id, version, config, api_key: draftKey?.trim() || undefined,
  })
}

export const requestRunStop = (tenant: string, id: string) =>
  api<Run>(runPath(id) + '/cancel', 'POST', { tenant_id: tenant })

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

export function dateTime(value?: string, timeZone?: string) {
  if (!value) return '—'
  try {
    return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short', timeZone }).format(new Date(value))
  } catch (error) {
    if (error instanceof RangeError) return value
    throw error
  }
}
