export interface Connection {
  id: string;
  name: string;
  baseUrl: string;
  tenantId: string;
  appKey: string;
  configKey: string;
  platformKey: string;
}
export interface Page<T> {
  items: T[];
  has_more: boolean;
  next_cursor?: string;
}
export interface Resource {
  id: string;
  version: number;
  [key: string]: unknown;
}
export interface Conversation {
  id: string;
  title?: string;
  tenant_id: string;
  agent_id: string;
  binding_id: string;
  status: string;
  blocked: boolean;
  updated_at: string;
  seq: string;
}
export interface Content {
  type: string;
  text?: string;
  file_id?: string;
}
export interface Message {
  id: string;
  conversation_id: string;
  run_id: string;
  role: string;
  seq: string;
  content: Content[];
  tool_calls?: { id: string; name: string; arguments: string }[];
  created_at: string;
}
export interface Run {
  id: string;
  status: string;
  conversation_id: string;
  input: { content: Content[] };
  error?: { code: string; message: string };
  cancel_requested: boolean;
  usage?: { total_tokens: number };
  created_at: string;
}
export interface Snapshot {
  conversation: Conversation;
  messages: Message[];
  pending_runs: Run[];
  last_event_id: string;
  up_to_seq: string;
}
export interface Agent {
  id: string;
  binding_ids: string[];
}
export interface SSEEvent {
  event: string;
  data: string;
  id?: string;
}
