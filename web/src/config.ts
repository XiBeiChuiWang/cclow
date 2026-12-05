import type { Kind, Resource } from './api'
import { agentPolicy } from './console'

export const providers = {
  openai: {
    name: 'OpenAI',
    protocol: 'responses',
    endpoint: 'https://api.openai.com/v1',
    model: 'gpt-5-mini',
    context_window: 400000,
    supports_image: true,
    supports_pdf: true,
  },
  deepseek: {
    name: 'DeepSeek',
    protocol: 'responses',
    endpoint: 'https://api.deepseek.com',
    model: 'deepseek-flash',
    context_window: 1048576,
    supports_image: true,
    supports_pdf: false,
  },
  seed: {
    name: '火山方舟 Seed',
    protocol: 'responses',
    endpoint: 'https://ark.cn-beijing.volces.com/api/v3',
    model: 'doubao-seed-2-1-pro-260915',
    context_window: 1048576,
    supports_image: true,
    supports_pdf: false,
  },
  demo: {
    name: '本地演示',
    protocol: 'responses',
    endpoint: '',
    model: 'demo',
    context_window: 32768,
    supports_image: false,
    supports_pdf: false,
  },
  custom: {
    name: '自定义',
    protocol: 'responses',
    endpoint: '',
    model: '',
    context_window: 32768,
    supports_image: false,
    supports_pdf: false,
  },
}

export function modelPreset(provider: keyof typeof providers) {
  const { name: _name, ...settings } = providers[provider]
  return { provider, ...settings }
}

export function newResource(kind: Kind, tenant: string): Resource {
  const defaults = {
    tenant: {},
    agent: { prompt: '', policy: agentPolicy(), shell: false },
    model: modelPreset('openai'),
    cli: {},
    skill: { text: '', requires_shell: false },
    mcp: { mode: 'http', args: [], tools: [] },
    account: { provider: '', owner: '', secret_env: {} },
    secret: { value: '' },
    feishu: { group_mode: 'mention', group_operators: [], enabled_commands: ['/new', '/compact'] },
  }
  return { kind, id: '', name: '', tenant_id: tenant, enabled: true, version: 0, data: defaults[kind] }
}
