import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'
import { createServer } from 'vite'
import type * as AdminAPI from '../src/api.ts'

let server: Awaited<ReturnType<typeof createServer>>
let adminAPI: typeof AdminAPI
let labels: typeof import('../src/userLabels.ts')

before(async () => {
  server = await createServer({
    configFile: false,
    optimizeDeps: { noDiscovery: true },
    server: { middlewareMode: true, hmr: false },
  })
  adminAPI = (await server.ssrLoadModule('/src/api.ts')) as typeof AdminAPI
  labels = await server.ssrLoadModule('/src/userLabels.ts') as typeof labels
})

after(async () => {
  await server?.close()
})

const user = {
  id: 'person/01',
  tenant_id: 'project&west',
  display_name: '林乔',
  enabled: true,
  created_at: '2026-12-06T23:00:00Z',
  last_seen_at: '2026-12-07T01:00:00Z',
  identities: [{ source: 'feishu', issuer: 'feishu-tenant', subject: 'ou_sample', application: 'app-a' }],
} satisfies AdminAPI.ProjectUser

test('Feishu labels never fall back to the Open ID and API labels retain the external identifier', () => {
  const unnamed = { ...user, display_name: '' }
  assert.equal(labels.projectUserLabel(user), '林乔')
  assert.match(labels.projectUserLabel(unnamed), /^飞书用户 · /)
  assert.ok(!labels.projectUserLabel(unnamed).includes('ou_sample'))
  const external = { ...unnamed, identities: [{ source: 'api' as const, issuer: 'application', subject: 'customer-42', application: 'application' }] }
  assert.equal(labels.projectUserLabel(external), 'customer-42')
  assert.deepEqual(labels.feishuRecipients([user, external], 'feishu-tenant'), [{ openID: 'ou_sample', name: '林乔' }])
  assert.deepEqual(labels.feishuRecipients([user, external], 'other-bot'), [])
  const authorization = { id: 'grant', provider: 'platform:lark-cli', status: 'active' as const,
    metadata: { provider_account_id: 'ou_sample' } }
  assert.equal(labels.cliAuthorizationLabel(authorization, user), '林乔')
  assert.ok(!labels.cliAuthorizationLabel(authorization, unnamed).includes('ou_sample'))
})

test('schedule creators display the administrator, the user’s name or a short project user ID', () => {
  assert.equal(labels.scheduleCreatorLabel({ admin_created: true, created_by: 'qa-admin' }, [user]), 'qa-admin')
  assert.equal(labels.scheduleCreatorLabel({ admin_created: false, creator_user_id: user.id }, [user]), '林乔')
  assert.match(labels.scheduleCreatorLabel({ admin_created: false, creator_user_id: user.id }, []), /^飞书用户 · /)
})

test('loads project users with the selected tenant and reads their identity information', async (t) => {
  t.mock.method(globalThis, 'fetch', async (url: string, request: RequestInit) => {
    assert.equal(url, '/admin/v1/users?tenant_id=project%26west')
    assert.equal(request.method, 'GET')
    return Response.json({ items: [user] })
  })
  assert.deepEqual(await adminAPI.listProjectUsers(user.tenant_id), [user])
})

test('rejects a list response without the items envelope', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => Response.json([user]))
  await assert.rejects(adminAPI.listProjectUsers(user.tenant_id), /列表响应格式不正确/)
})

test('writes false explicitly when disabling a project user', async (t) => {
  t.mock.method(globalThis, 'fetch', async (url: string, request: RequestInit) => {
    assert.equal(url, '/admin/v1/users/person%2F01?tenant_id=project%26west')
    assert.equal(request.method, 'PUT')
    assert.equal(new Headers(request.headers).get('X-CSRF-Token'), 'test-csrf')
    assert.deepEqual(JSON.parse(String(request.body)), { enabled: false })
    return Response.json({ ...user, enabled: false })
  })
  adminAPI.setCSRF('test-csrf')
  try {
    assert.deepEqual(await adminAPI.setProjectUserEnabled(user.tenant_id, user.id, false), { ...user, enabled: false })
  } finally {
    adminAPI.setCSRF('')
  }
})

test('loads authorization metadata for one project user', async (t) => {
  const authorization = {
    id: 'account/123',
    provider: 'github',
    status: 'refreshable',
    authorized_at: '2026-12-06T23:15:00Z',
    metadata: {
      provider_account_id: '42',
      login: 'qiaolin',
      display_name: '林乔',
      issuer: 'github.com',
      scopes: ['repo'],
      expires_at: '2026-12-07T00:15:00Z',
      refresh_expires_at: '2026-12-08T00:15:00Z',
    },
  }
  t.mock.method(globalThis, 'fetch', async (url: string, request: RequestInit) => {
    assert.equal(url, '/admin/v1/users/person%2F01/authorizations?tenant_id=project%26west')
    assert.equal(request.method, 'GET')
    return Response.json({ items: [authorization] })
  })
  assert.deepEqual(await adminAPI.listUserAuthorizations(user.tenant_id, user.id), [authorization])
})

test('revokes the selected local authorization by its record ID and accepts an empty response', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async (url: string, request: RequestInit) => {
    assert.equal(url, '/admin/v1/users/person%2F01/authorizations/account%2F123/revoke?tenant_id=project%26west')
    assert.equal(request.method, 'POST')
    assert.equal(request.body, undefined)
    return new Response(null, { status: 204 })
  })
  assert.equal(await adminAPI.revokeUserAuthorization(user.tenant_id, user.id, 'account/123'), undefined)
  assert.equal(fetch.mock.callCount(), 1)
})

test('deletes a schedule by its ID and tenant using the displayed version', async (t) => {
  t.mock.method(globalThis, 'fetch', async (url: string, request: RequestInit) => {
    assert.equal(url, '/admin/v1/schedules/schedule%2F01?tenant_id=project%26west')
    assert.equal(request.method, 'DELETE')
    assert.equal(new Headers(request.headers).get('X-CSRF-Token'), 'test-csrf')
    assert.deepEqual(JSON.parse(String(request.body)), { version: 3 })
    return new Response(null, { status: 204 })
  })
  adminAPI.setCSRF('test-csrf')
  try {
    assert.equal(await adminAPI.deleteSchedule(user.tenant_id, 'schedule/01', 3), undefined)
  } finally {
    adminAPI.setCSRF('')
  }
})
