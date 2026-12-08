export function agentPolicy(providerWindow = 32768) {
  const maxContext = Math.min(providerWindow || 32768, 32768)
  return {
    max_model_calls: 12,
    max_tool_calls: 24,
    max_seconds: 300,
    max_context: maxContext,
    max_output: Math.min(4096, Math.max(1, maxContext - 1)),
    compact_at_percent: 75,
    max_compactions: 2,
  }
}

export type ScheduleFrequency = 'daily' | 'weekly' | 'cron'

export function scheduleTiming(expression: string): { frequency: ScheduleFrequency; time: string; weekday: string } {
  const preset = /^([0-5]?\d)\s+([01]?\d|2[0-3])\s+\*\s+\*\s+([0-6]|\*)$/.exec(expression.trim())
  if (!preset) return { frequency: 'cron', time: '09:00', weekday: '1' }
  const [, minute, hour, weekday] = preset
  return {
    frequency: weekday === '*' ? 'daily' : 'weekly',
    time: hour.padStart(2, '0') + ':' + minute.padStart(2, '0'),
    weekday: weekday === '*' ? '1' : weekday,
  }
}

export function scheduleCron(frequency: ScheduleFrequency, time: string, weekday: string, expression: string) {
  if (frequency === 'cron') return expression.trim()
  const match = /^([01][0-9]|2[0-3]):([0-5][0-9])$/.exec(time)
  if (!match) return ''
  const [, hour, minute] = match
  return `${Number(minute)} ${Number(hour)} * * ${frequency === 'weekly' ? weekday : '*'}`
}

export type JSONRecord = Record<string, unknown>

export type StreamEvent = { id?: string; type: string; data: JSONRecord }

export function decodeEventFrames(input: string) {
  const frames = input.split(/\r?\n\r?\n/)
  return { pending: frames.pop() ?? '', frames }
}

export function extractEvent(frame: string): StreamEvent | undefined {
  const data: string[] = []
  let id: string | undefined
  let type: string | undefined
  for (const line of frame.split(/\r?\n/)) {
    const colon = line.indexOf(':')
    if (colon < 1) continue
    const value = line.slice(colon + 1).replace(/^ /, '')
    switch (line.slice(0, colon)) {
      case 'data':
        data.push(value)
        break
      case 'id':
        id = value
        break
      case 'event':
        type = value
        break
    }
  }
  if (!type || !data.length) return
  try {
    const body = JSON.parse(data.join('\n')) as JSONRecord
    if (!body || typeof body !== 'object' || Array.isArray(body)) return
    if (type.startsWith('stream.')) return { id, type, data: body }
    const payload = body.data
    if (!payload || typeof payload !== 'object' || Array.isArray(payload)) return
    return { id, type, data: { ...payload, ...(body.run_id ? { run_id: body.run_id } : {}) } }
  } catch {
    return
  }
}

export const terminalStatuses = ['succeeded', 'failed', 'canceled']

export function latestRun<T extends { version?: number }>(current: T | undefined, next: T): T {
  return current && (current.version ?? 0) > (next.version ?? 0) ? current : next
}

export type Preview = { text: string; attempt: string; settled?: boolean }
export type Previews = Record<string, Preview>

export function updatePreview(previews: Previews, event: StreamEvent): Previews {
  const run = event.data.run_id
  if (typeof run !== 'string' || !run) return previews
  if (event.type === 'run.status_changed' && terminalStatuses.includes(String(event.data.status))) {
    return { ...previews, [run]: { text: '', attempt: '', settled: true } }
  }
  if (event.type === 'message.committed' && event.data.role === 'assistant' && !previews[run]?.settled) {
    return { ...previews, [run]: { text: '', attempt: '' } }
  }
  if (event.type !== 'assistant.text_delta' || previews[run]?.settled) return previews
  const { attempt_id: attempt, delta } = event.data
  if (typeof attempt !== 'string' || typeof delta !== 'string') return previews
  const prefix = previews[run]?.attempt === attempt ? previews[run].text : ''
  return { ...previews, [run]: { attempt, text: prefix + delta } }
}
