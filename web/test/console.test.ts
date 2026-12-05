import assert from 'node:assert/strict'
import test from 'node:test'
import { agentPolicy, extractEvent, decodeEventFrames, updatePreview } from '../src/console.ts'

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
    'id: abc\r\nevent: message.committed\r\ndata: {"run_id":"r1"}\r\n\r\ndata: {',
  )
  assert.equal(first.pending, 'data: {')
  assert.deepEqual(extractEvent(first.frames[0]), {
    id: 'abc',
    type: 'message.committed',
    data: { run_id: 'r1' },
  })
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
