// Application integration example, kept outside the management browser bundle.
// APPLICATION_KEY identifies the calling service; user JWT adaptation is server-side.
import { randomUUID } from 'node:crypto';
const core = process.env.CCLOW_CORE_URL?.replace(/\/+$/, '');
const key = process.env.APPLICATION_KEY;
const binding = process.env.CCLOW_BINDING_ID;
if (!core || !key || !binding) throw new Error('Set CCLOW_CORE_URL, APPLICATION_KEY and CCLOW_BINDING_ID');
async function command(path, body) {
  const response = await fetch(core + path, {
    method: 'POST',
    headers: {Authorization: `Bearer ${key}`, 'Content-Type': 'application/json', 'Idempotency-Key': randomUUID()},
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error(`Core returned ${response.status}: ${(await response.json()).code}`);
  return response.json();
}
const conversation = await command('/v1/conversations', {binding_id: binding, external_context_key: process.env.CCLOW_CONTEXT || randomUUID()});
const run = await command(`/v1/conversations/${conversation.id}/runs`, {source_request_id: randomUUID(), input: {content: [{type: 'text', text: process.argv[2] || '你好'}]}});
process.stdout.write(`Conversation ${conversation.id}, Run ${run.id}\n`);
const response = await fetch(`${core}/v1/conversations/${conversation.id}/events/stream`, {headers: {Authorization: `Bearer ${key}`, Accept: 'text/event-stream'}});
if (!response.ok || !response.body) throw new Error(`SSE returned ${response.status}`);
// Frames with an ID are durable facts. Persist the last ID and send Last-Event-ID
// on reconnect. Delta/control frames have no persistent ID; committed text wins.
for await (const chunk of response.body) process.stdout.write(chunk);
// Disconnecting does not cancel the Run. Send POST /v1/runs/{id}/cancellations
// with an Idempotency-Key when the application explicitly requests cancellation.
