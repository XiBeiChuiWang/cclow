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

export type JSONRecord = Record<string, unknown>

export type StreamEvent = { id?: string; type: string; data: JSONRecord }

export function decodeEventFrames(input: string) {
  const frames = input.split(/\r?\n\r?\n/)
  return { pending: frames.pop() ?? '', frames }
}

export function extractEvent(frame: string): StreamEvent | undefined {
  const data: string[] = []
  let id: string | undefined
  let type = 'message'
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
  if (!data.length) return
  try {
    const body = JSON.parse(data.join('\n')) as JSONRecord
    const payload = typeof body.data === 'object' && body.data !== null ? (body.data as JSONRecord) : body
    return {
      id,
      type: typeof body.type === 'string' ? body.type : type,
      data: { ...payload, ...(body.run_id ? { run_id: body.run_id } : {}) },
    }
  } catch {
    return
  }
}

export const terminalStatuses = ['succeeded', 'failed', 'canceled', 'cancelled']

export type Preview = { text: string; attempt: string; settled?: boolean }
export type Previews = Record<string, Preview>

export function updatePreview(previews: Previews, event: StreamEvent): Previews {
  const run = String(event.data.run_id ?? '')
  if (!run) return previews
  if (event.type === 'run.status_changed' && terminalStatuses.includes(String(event.data.status))) {
    return { ...previews, [run]: { text: '', attempt: '', settled: true } }
  }
  if (event.type === 'message.committed' && event.data.role === 'assistant' && !previews[run]?.settled) {
    return { ...previews, [run]: { text: '', attempt: '' } }
  }
  if (event.type !== 'assistant.text_delta' || previews[run]?.settled) return previews
  const attempt = String(event.data.attempt_id ?? event.data.model_attempt_id ?? '')
  const text = String(event.data.delta ?? event.data.text ?? '')
  const prefix = previews[run]?.attempt === attempt ? previews[run].text : ''
  return { ...previews, [run]: { attempt, text: prefix + text } }
}
