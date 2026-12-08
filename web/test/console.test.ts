import assert from 'node:assert/strict'
import test from 'node:test'
import { agentPolicy, extractEvent, decodeEventFrames, latestRun, scheduleCron, scheduleTiming, updatePreview } from '../src/console.ts'

test('uses the configured defaults and bounds context by the provider window', () => {
  assert.deepEqual(agentPolicy(16000), {
    max_model_calls: 12,
    max_tool_calls: 24,
    max_seconds: 300,
    max_context: 16000,
    max_output: 4096,
    compact_at_percent: 75,
    max_compactions: 2,
  })
  assert.equal(agentPolicy(128000).max_context, 32768)
})

test('keeps incomplete event frames across chunks and handles CRLF', () => {
  const first = decodeEventFrames(
    'id: abc\r\nevent: message.committed\r\ndata: {"run_id":"r1","type":"message.committed","data":{"role":"assistant"}}\r\n\r\ndata: {',
  )
  assert.equal(first.pending, 'data: {')
  assert.deepEqual(extractEvent(first.frames[0]), {
    id: 'abc',
    type: 'message.committed',
    data: { run_id: 'r1', role: 'assistant' },
  })
})

test('only stream control events use a flat SSE payload', () => {
  assert.deepEqual(extractEvent('event: stream.ready\ndata: {"event_cursor":"c1:3"}'), {
    id: undefined,
    type: 'stream.ready',
    data: { event_cursor: 'c1:3' },
  })
  assert.equal(extractEvent('event: message.committed\ndata: {"run_id":"r1"}'), undefined)
})

test('model retries replace a draft and settled runs ignore late text', () => {
  const preview = updatePreview(
    {},
    { type: 'assistant.text_delta', data: { run_id: 'r1', attempt_id: 'a1', delta: 'draft' } },
  )
  const retry = updatePreview(preview, {
    type: 'assistant.text_delta',
    data: { run_id: 'r1', attempt_id: 'a2', delta: 'new' },
  })
  assert.equal(retry.r1.text, 'new')
  const settled = updatePreview(retry, {
    type: 'run.status_changed',
    data: { run_id: 'r1', status: 'succeeded' },
  })
  const after = updatePreview(settled, {
    type: 'assistant.text_delta',
    data: { run_id: 'r1', attempt_id: 'a2', delta: 'late' },
  })
  assert.equal(after.r1.text, '')
})

test('a delta without canonical fields leaves the preview unchanged', () => {
  const preview = { r1: { text: 'draft', attempt: 'a1' } }
  const result = updatePreview(preview, {
    type: 'assistant.text_delta',
    data: { run_id: 'r1', model_attempt_id: 'a2', text: 'obsolete payload' },
  })
  assert.deepEqual(result, preview)
})

test('daily and weekly schedules use local clock time and standard Cron weekday numbering', () => {
  assert.equal(scheduleCron('daily', '09:05', '1', ''), '5 9 * * *')
  assert.equal(scheduleCron('weekly', '00:00', '0', ''), '0 0 * * 0')
  assert.equal(scheduleCron('weekly', '23:59', '6', ''), '59 23 * * 6')
})

test('custom Cron expressions preserve the entered schedule and unset preset time stays invalid', () => {
  assert.equal(scheduleCron('cron', '09:05', '1', '  */10 9-17 * * 1-5  '), '*/10 9-17 * * 1-5')
  assert.equal(scheduleCron('daily', '', '1', ''), '')
})

test('editing a preset restores its clock time without simplifying custom Cron expressions', () => {
  assert.deepEqual(scheduleTiming('5 9 * * *'), { frequency: 'daily', time: '09:05', weekday: '1' })
  assert.deepEqual(scheduleTiming('45 2 * * 0'), { frequency: 'weekly', time: '02:45', weekday: '0' })
  assert.equal(scheduleTiming('0 6 * * 1-5').frequency, 'cron')
})

test('a stale refresh cannot replace a stopped run', () => {
  const active = { version: 3, status: 'running' }
  const stopped = { version: 4, status: 'canceled' }
  assert.equal(latestRun(active, stopped), stopped)
  assert.equal(latestRun(stopped, active), stopped)
})
