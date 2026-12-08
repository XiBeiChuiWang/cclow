import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import {
  ArrowLeft,
  ArrowUpRight,
  Bot,
  FlaskConical,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import {
  api,
  checkResource,
  dateTime,
  deleteResource,
  errorText,
  params,
  previewGitHubSkill,
  resources,
  retryDelivery,
  saveResource,
  testModelConnectivity,
} from './api'
import type { FeishuStatus, GitHubSkillSource, Kind, ModelProbe, Ref, Resource, ResourceCredentials } from './api'
import { agentPolicy } from './console'
import type { JSONRecord } from './console'
import { modelPreset, newResource, providers } from './config'
import {
  Drawer,
  Empty,
  Field,
  kindNames,
  LinkButton,
  Loading,
  Notice,
  PageHeading,
  Panel,
  RefSelect,
  Status,
  Toggle,
  keyForRef,
  parseRef,
  refKey,
  useResourceData,
} from './ui'

const textValue = (value: unknown) => (typeof value === 'string' ? value : '')
const lines = (value: string) =>
  value
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
const array = <T,>(value: unknown): T[] => (Array.isArray(value) ? (value as T[]) : [])
const json = (value: unknown) => JSON.stringify(value, null, 2)

type Catalog = Partial<Record<Kind, Resource[]>>
type Binding = { ref: Ref; mode?: string; account?: string; background_account?: string; tools?: string[] }
const getRef = (value: unknown) => value as Ref | undefined

const supportedKinds: Record<string, Kind[]> = {
  platform: ['model', 'skill', 'cli'],
  project: ['model', 'skill', 'cli', 'mcp', 'account'],
  access: ['feishu'],
}

export function ResourceArea({
  area,
  tenant,
  agent,
  onAgent,
  onTry,
  onProject,
  onSaved,
}: {
  area: 'platform' | 'project' | 'access' | 'agents' | 'projects' | 'settings'
  tenant: string
  agent: string
  onAgent: (id: string) => void
  onTry: (id: string) => void
  onProject: (id: string) => void
  onSaved?: () => void
}) {
  const [tab, setTab] = useState<Kind>()
  const [editing, setEditing] = useState<Resource>()
  const [deleting, setDeleting] = useState<Resource>()
  const kinds = supportedKinds[area] ?? []
  const kind = kinds.includes(tab as Kind) ? tab! : (kinds[0] ?? (area === 'agents' ? 'agent' : 'tenant'))
  const scope = ['platform', 'projects', 'settings'].includes(area) ? '' : tenant
  const { data, error, reload } = useResourceData(() => resources(scope, kind), [scope, kind])
  const title = {
    platform: '公共资源',
    project: '项目资源',
    access: '飞书机器人',
    agents: 'Agent',
    projects: '项目',
    settings: '项目设置',
  }[area]
  const description = {
    platform: '管理可供各项目使用的模型、Skill 和 CLI。',
    project: '在当前项目内配置模型、Skill、CLI 和 MCP。',
    access: '为当前项目配置飞书长连接和消息路由。',
    agents: '配置模型、提示词和执行权限，在工作台验证行为。',
    projects: '选择要管理的项目，或创建新项目。',
    settings: '管理当前项目的名称和启用状态。',
  }[area]
  const entries = (data ?? []).filter((item) => area !== 'settings' || item.id === tenant)
  const selected = agent && entries.find((item) => item.id === agent)
  const startNew = () => {
    if (kind === 'agent') {
      onAgent('~new')
    } else {
      setEditing(newResource(kind, scope))
    }
  }
  function onSave(saved: Resource) {
    reload()
    setEditing(undefined)
    if (kind === 'agent') onAgent(saved.id)
    if (area === 'projects' && saved.version === 1) onProject(saved.id)
    onSaved?.()
  }
  const confirmation = deleting && (
    <DeleteResourceConfirmation
      resource={deleting}
      onClose={() => setDeleting(undefined)}
      onDeleted={() => {
        reload()
        setDeleting(undefined)
        setEditing(undefined)
        if (deleting.kind === 'agent') onAgent('')
        if (deleting.kind === 'tenant' && deleting.id === tenant) onProject('')
        onSaved?.()
      }}
    />
  )
  if (area === 'agents' && agent && (selected || agent === '~new')) {
    const resource = selected || newResource('agent', tenant)
    return (
      <>
        <AgentEditor
          key={resource.id + ':' + resource.version}
          resource={resource}
          onSave={onSave}
          onBack={() => {
            setEditing(undefined)
            onAgent('')
          }}
          onTry={onTry}
          onDelete={() => setDeleting(resource)}
        />
        {confirmation}
      </>
    )
  }
  return (
    <>
      <PageHeading
        title={title}
        description={description}
        actions={
          <>
            <button className="secondary icon-btn" aria-label="刷新列表" onClick={reload}>
              <RefreshCw size={16} />
            </button>
            {area !== 'settings' && (
              <button className="primary" onClick={startNew}>
                <Plus size={17} />
                新建{kindNames[kind]}
              </button>
            )}
          </>
        }
      />
      {kinds.length > 1 && (
        <div className="tabs" aria-label="资源类型">
          {kinds.map((item) => (
            <button
              key={item}
              className={item === kind ? 'selected' : ''}
              onClick={() => {
                setTab(item)
                setEditing(undefined)
              }}
            >
              {kindNames[item]}
            </button>
          ))}
        </div>
      )}
      {error && <Notice message={error} />}
      {!data && !error && <Loading />}
      {data && (
        <div className="surface">
          {!entries.length ? (
            <Empty
              title={`暂无${kindNames[kind]}`}
              description={kind === 'agent' ? '先创建一个 Agent，再进入工作台试跑。' : undefined}
              action={
                area !== 'settings' && (
                  <button className="secondary" onClick={startNew}>
                    <Plus size={16} />
                    新建{kindNames[kind]}
                  </button>
                )
              }
            />
          ) : kind === 'feishu' ? (
            <div className="feishu-grid">
              {entries.map((item) => (
                <BotCard
                  key={item.id + item.version}
                  resource={item}
                  onEdit={() => setEditing(item)}
                  onDelete={() => setDeleting(item)}
                />
              ))}
            </div>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>名称</th>
                    <th>标识</th>
                    <th>状态</th>
                    <th>版本</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {entries.map((item) => (
                    <tr key={item.id}>
                      <td>
                        <strong>{item.name || item.id}</strong>
                        {kind === 'skill' && !!item.data.cli_only && (
                          <span className="tag table-tag">CLI 配套</span>
                        )}
                        {kind === 'model' && (
                          <small className="table-detail">{textValue(item.data.model)}</small>
                        )}
                      </td>
                      <td>
                        <code>{item.id}</code>
                      </td>
                      <td>
                        <Status value={item.enabled ? 'enabled' : 'disabled'} />
                      </td>
                      <td>v{item.version}</td>
                      <td>
                        {kind === 'account' && !!item.data.feishu_binding_id ? (
                          <small>随飞书机器人配置</small>
                        ) : (
                          <div className="row-actions">
                            {area === 'projects' && (
                              <LinkButton onClick={() => onProject(item.id)}>打开项目</LinkButton>
                            )}
                            <button
                              className="text-button"
                              onClick={() => (kind === 'agent' ? onAgent(item.id) : setEditing(item))}
                            >
                              <Pencil size={14} />
                              编辑
                            </button>
                            {kind === 'model' && <ModelConnectivity resource={item} />}
                            {kind === 'agent' && item.enabled && (
                              <LinkButton onClick={() => onTry(item.id)}>试跑</LinkButton>
                            )}
                            <button className="text-button danger-text" onClick={() => setDeleting(item)}>
                              <Trash2 size={14} />
                              删除
                            </button>
                          </div>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
      {area === 'access' && <Deliveries tenant={tenant} />}
      {editing && (
        <Drawer
          title={editing.version ? `编辑${kindNames[kind]}` : `新建${kindNames[kind]}`}
          onClose={() => setEditing(undefined)}
        >
          <ResourceForm resource={editing} onSave={onSave} onClose={() => setEditing(undefined)} />
        </Drawer>
      )}
      {confirmation}
    </>
  )
}

function DeleteResourceConfirmation({
  resource,
  onClose,
  onDeleted,
}: {
  resource: Resource
  onClose: () => void
  onDeleted: () => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function remove() {
    setBusy(true)
    setError('')
    try {
      await deleteResource(resource)
      onDeleted()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Drawer
      title={'删除' + kindNames[resource.kind]}
      onClose={() => {
        if (!busy) onClose()
      }}
    >
      <div className="form-stack">
        <p>删除「{resource.name || resource.id}」后，它将从配置中移除，已有会话和任务记录会保留。</p>
        {error && <Notice message={error} />}
        <div className="form-footer">
          <button type="button" className="secondary" disabled={busy} onClick={onClose}>
            取消
          </button>
          <button type="button" className="danger" disabled={busy} onClick={remove}>
            {busy ? '删除中…' : '确认删除'}
          </button>
        </div>
      </div>
    </Drawer>
  )
}

function BotCard({
  resource,
  onEdit,
  onDelete,
}: {
  resource: Resource
  onEdit: () => void
  onDelete: () => void
}) {
  const {
    data: status,
    error,
    reload,
  } = useResourceData(
    () =>
      api<FeishuStatus>(
        '/feishu/' + encodeURIComponent(resource.id) + '/status' + params({ tenant_id: resource.tenant_id }),
      ),
    [resource.id, resource.tenant_id],
  )
  return (
    <article className="bot-card">
      <div className="bot-title">
        <span className="card-icon violet">
          <Bot size={19} />
        </span>
        <div>
          <h3>{resource.name}</h3>
          <code>{textValue(resource.data.app_id)}</code>
        </div>
        <Status
          value={
            resource.enabled
              ? status
                ? status.connected
                  ? 'connected'
                  : 'disconnected'
                : 'pending'
              : 'disabled'
          }
        />
      </div>
      <dl className="facts">
        <div>
          <dt>绑定 Agent</dt>
          <dd>{textValue(resource.data.agent_id)}</dd>
        </div>
        <div>
          <dt>最近事件</dt>
          <dd>{dateTime(status?.last_event_at)}</dd>
        </div>
        <div>
          <dt>最近消息投递</dt>
          <dd>{status?.delivery_state ? <Status value={status.delivery_state} /> : '—'}</dd>
        </div>
        {status?.auth_link_state && (
          <div>
            <dt>最近授权链接</dt>
            <dd>{status.auth_link_state === 'sent' ? '已发出' : '发送失败'}</dd>
          </div>
        )}
      </dl>
      {(status?.last_error || error) && <Notice message={status?.last_error || error} />}
      <div className="actions">
        <button className="secondary" onClick={onEdit}>
          编辑配置
        </button>
        <button className="text-button" onClick={reload}>
          <RefreshCw size={14} />
          刷新状态
        </button>
        <button className="text-button danger-text" onClick={onDelete}>
          <Trash2 size={14} />
          删除
        </button>
      </div>
    </article>
  )
}

function ModelConnectivity({
  resource,
  draftKey,
  disabled = false,
}: {
  resource: Resource
  draftKey?: string
  disabled?: boolean
}) {
  const [testing, setTesting] = useState(false)
  const [result, setResult] = useState<ModelProbe>()
  const [error, setError] = useState('')
  const generation = useRef(0)
  useEffect(() => {
    setTesting(false)
    setResult(undefined)
    setError('')
    return () => { generation.current++ }
  }, [resource.data, draftKey])

  async function test() {
    const request = ++generation.current
    setTesting(true)
    setResult(undefined)
    setError('')
    try {
      const next = await testModelConnectivity(resource, draftKey)
      if (generation.current === request) setResult(next)
    } catch (err) {
      if (generation.current === request) setError(errorText(err))
    } finally {
      if (generation.current === request) setTesting(false)
    }
  }

  const detail = result && [
    result.ok ? '连通性测试通过' : (result.message || '连通性测试失败'),
    result.http_status ? `HTTP ${result.http_status}` : '',
    result.elapsed_ms > 0 ? `${result.elapsed_ms} ms` : '',
  ].filter(Boolean).join(' · ')

  return (
    <div className="model-connectivity">
      <button
        type="button"
        className="text-button"
        disabled={disabled || testing || !textValue(resource.data.model).trim()}
        onClick={() => void test()}
      >
        <FlaskConical size={15} />
        {testing ? '正在测试…' : '测试连通性'}
      </button>
      {(detail || error) && (
        <small role="status" className={result?.ok ? 'success-text' : 'danger-text'}>
          {detail || error}
        </small>
      )}
    </div>
  )
}

function ResourceForm({
  resource,
  onSave,
  onClose,
}: {
  resource: Resource
  onSave: (saved: Resource) => void
  onClose: () => void
}) {
  const [form, setForm] = useState(resource)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [check, setCheck] = useState<JSONRecord>()
  const [inlineSecret, setInlineSecret] = useState('')
  const [installedDirectory, setInstalledDirectory] = useState('')
  const initialSkillSource = resource.data.source as GitHubSkillSource | undefined
  const [githubRepository, setGitHubRepository] = useState(initialSkillSource?.repository ?? '')
  const [githubRef, setGitHubRef] = useState(initialSkillSource?.ref ?? initialSkillSource?.commit ?? '')
  const [githubDirectory, setGitHubDirectory] = useState(initialSkillSource?.directory ?? '')
  const [mapDrafts, setMapDrafts] = useState<Record<string, string>>({})
  const [envDrafts, setEnvDrafts] = useState<{ name: string; value: string }[]>([])
  const [removedEnv, setRemovedEnv] = useState<string[]>([])
  const tenant = form.tenant_id
  const skillSource = form.data.source as GitHubSkillSource | undefined
  const { data: catalog, error: catalogError } = useResourceData(
    () => loadCatalog(tenant, catalogKinds(form.kind)),
    [tenant, form.kind],
  )
  const set = (key: string, value: unknown) =>
    setForm((previous) => ({ ...previous, data: { ...previous.data, [key]: value } }))
  const change = (update: Partial<Resource>) => setForm((previous) => ({ ...previous, ...update }))
  const field = (
    label: string,
    key: string,
    options: { required?: boolean; hint?: string; type?: string; wide?: boolean } = {},
  ) => (
    <Field label={label} hint={options.hint} wide={options.wide}>
      <input
        type={options.type || 'text'}
        required={options.required}
        value={textValue(form.data[key])}
        onChange={(event) => set(key, event.target.value)}
      />
    </Field>
  )
  const choice = (label: string, key: string, options: [string, string][], optional = false) => (
    <Field label={label}>
      <select
        value={textValue(form.data[key])}
        required={!optional}
        onChange={(event) => set(key, event.target.value)}
      >
        {optional && <option value="">未选择</option>}
        {options.map(([value, display]) => (
          <option key={value} value={value}>
            {display}
          </option>
        ))}
      </select>
    </Field>
  )
  const memo = (label: string, key: string, hint?: string, isArray = false) => (
    <Field label={label} hint={hint} wide>
      <textarea
        rows={3}
        value={isArray ? array<string>(form.data[key]).join('\n') : textValue(form.data[key])}
        onChange={(event) => set(key, isArray ? event.target.value.split('\n') : event.target.value)}
      />
    </Field>
  )
  const mapping = (label: string, key: string, hint: string) => (
    <Field label={label} hint={hint} wide>
      <textarea
        rows={3}
        value={mapDrafts[key] ?? json(form.data[key] ?? {})}
        onChange={(event) => setMapDrafts((previous) => ({ ...previous, [key]: event.target.value }))}
      />
    </Field>
  )
  const deselectable = (label: string, key: string, options: Resource[]) => (
    <Field label={label}>
      <select required value={textValue(form.data[key])} onChange={(event) => set(key, event.target.value)}>
        <option value="">请选择</option>
        {textValue(form.data[key]) && !options.some((item) => item.id === form.data[key]) && (
          <option value={textValue(form.data[key])}>{textValue(form.data[key])}</option>
        )}
        {options.map((item) => (
          <option key={item.id} value={item.id}>
            {item.name}
            {!item.enabled ? ' · 已停用' : ''}
          </option>
        ))}
      </select>
    </Field>
  )
  const credentialInput = (label: string, required = false) => {
    const configured = Boolean(textValue(form.data.secret_ref))
    return (
      <Field label={label} hint={configured ? '已配置，留空保留原密钥。' : '保存时加密存储。'} wide>
        <input
          type="password"
          autoComplete="new-password"
          required={required && !configured}
          value={inlineSecret}
          onChange={(event) => setInlineSecret(event.target.value)}
        />
      </Field>
    )
  }
  const environmentCredentials = (key: string) => (
    <fieldset className="checkset wide">
      <legend>环境变量凭证</legend>
      {Object.keys((form.data[key] as Record<string, string> | undefined) ?? {}).map((name) => (
        <div key={name} className="actions">
          <code>{name}</code>
          <button
            type="button"
            className="text-button danger-text"
            onClick={() =>
              setRemovedEnv((current) =>
                current.includes(name) ? current.filter((item) => item !== name) : [...current, name],
              )
            }
          >
            {removedEnv.includes(name) ? '撤销移除' : '移除'}
          </button>
        </div>
      ))}
      {envDrafts.map((entry, index) => (
        <div key={index} className="fields">
          <Field label="变量名">
            <input
              required
              pattern="[A-Za-z_][A-Za-z0-9_]*"
              value={entry.name}
              onChange={(event) =>
                setEnvDrafts((items) =>
                  items.map((item, i) => (i === index ? { ...item, name: event.target.value } : item)),
                )
              }
            />
          </Field>
          <Field label="变量值">
            <input
              type="password"
              autoComplete="new-password"
              required
              value={entry.value}
              onChange={(event) =>
                setEnvDrafts((items) =>
                  items.map((item, i) => (i === index ? { ...item, value: event.target.value } : item)),
                )
              }
            />
          </Field>
          <button
            type="button"
            className="text-button danger-text"
            onClick={() => setEnvDrafts((items) => items.filter((_, i) => i !== index))}
          >
            取消新增
          </button>
        </div>
      ))}
      <button
        type="button"
        className="text-button"
        onClick={() => setEnvDrafts((items) => [...items, { name: '', value: '' }])}
      >
        <Plus size={15} /> 添加或更新环境变量
      </button>
    </fieldset>
  )
  async function persist(event?: FormEvent) {
    event?.preventDefault()
    setBusy(true)
    setError('')
    setSuccess('')
    try {
      const data = { ...form.data }
      if (form.kind === 'account' && textValue(data.expires_at)) {
        data.expires_at = new Date(textValue(data.expires_at)).toISOString()
      } else if (form.kind === 'account') delete data.expires_at
      for (const [key, value] of Object.entries(mapDrafts)) {
        const mapped: unknown = JSON.parse(value || '{}')
        if (
          !mapped ||
          typeof mapped !== 'object' ||
          Array.isArray(mapped) ||
          Object.values(mapped).some((item) => typeof item !== 'string')
        ) {
          throw new Error('映射必须是键和值均为字符串的 JSON 对象。')
        }
        data[key] = mapped
      }
      for (const key of ['args', 'group_operators']) {
        if (Array.isArray(data[key])) data[key] = lines(array<string>(data[key]).join('\n'))
      }
      const credentials: ResourceCredentials = {}
      const secretValue = inlineSecret.trim()
      if (form.kind === 'feishu' && !secretValue && !textValue(data.secret_ref)) {
        throw new Error('请填写 App Secret。')
      }
      if (secretValue) credentials.value = secretValue
      if (envDrafts.length) {
        credentials.env = Object.fromEntries(envDrafts.map(({ name, value }) => [name, value]))
      }
      if (removedEnv.length) credentials.remove_env = removedEnv
      const saved = await saveResource({ ...form, data }, credentials)
      onSave(saved)
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  async function validate() {
    setBusy(true)
    setError('')
    setSuccess('')
    setCheck(undefined)
    try {
      const result = await checkResource(resource)
      setCheck(result)
      setSuccess('检查通过')
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  async function preview(file: File) {
    setBusy(true)
    setError('')
    setSuccess('')
    try {
      const payload = new FormData()
      payload.set('file', file)
      const result = await api<JSONRecord>('/skills/preview' + params({ tenant_id: tenant }), 'POST', payload)
      applySkillPreview(result)
      setSuccess('预览已载入，保存后发布。')
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  function applySkillPreview(result: JSONRecord) {
    setForm((previous) => {
      const data = { ...previous.data, ...result }
      if (!result.source) delete data.source
      return { ...previous, data }
    })
  }

  async function previewFromGitHub() {
    setBusy(true)
    setError('')
    setSuccess('')
    try {
      const result = await previewGitHubSkill(tenant, {
        repository: githubRepository.trim(),
        ref: githubRef.trim() || undefined,
        directory: githubDirectory.trim() || undefined,
      })
      applySkillPreview(result)
      setSuccess('GitHub 预览已载入，保存后发布。')
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  async function previewInstalled() {
    setBusy(true)
    setError('')
    setSuccess('')
    try {
      const result = await api<JSONRecord>('/skills/preview-installed', 'POST', {
        directory: installedDirectory.trim(),
      })
      applySkillPreview(result)
      setSuccess('已载入安装目录中的 Skill，保存后发布。')
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="form-stack" onSubmit={persist}>
      {catalogError && <Notice message={catalogError} />}
      <div className="fields">
        <Field label="名称">
          <input required value={form.name} onChange={(event) => change({ name: event.target.value })} />
        </Field>
        <Field label="标识" hint={form.version ? '保存后固定' : '例如 support-agent'}>
          <input
            required
            pattern="[A-Za-z0-9_.\-]+"
            disabled={!!form.version}
            value={form.id}
            onChange={(event) => change({ id: event.target.value })}
          />
        </Field>
        <Toggle label="启用" checked={form.enabled} set={(enabled) => change({ enabled })} />
      </div>
      {form.kind === 'model' && (
        <section className="fields configuration">
          <Field label="供应商预设">
            <select
              value={textValue(form.data.provider)}
              onChange={(event) => {
                const provider = event.target.value as keyof typeof providers
                setForm((previous) => ({
                  ...previous,
                  data: { ...previous.data, ...modelPreset(provider) },
                }))
              }}
            >
              {Object.entries(providers).map(([value, provider]) => (
                <option key={value} value={value}>
                  {provider.name}
                </option>
              ))}
            </select>
          </Field>
          {choice('协议', 'protocol', [['responses', 'Responses API']])}
          {field('模型 ID', 'model', { required: true })}
          {field('API Base URL', 'endpoint', { required: form.data.provider !== 'demo', type: 'url' })}
          <Field label="模型上下文窗口">
            <input
              type="number"
              min={1}
              required
              value={Number(form.data.context_window || 0)}
              onChange={(event) => set('context_window', event.target.valueAsNumber)}
            />
          </Field>
          {form.data.provider !== 'demo' && credentialInput('API Key')}
          <div className="wide">
            <ModelConnectivity resource={form} draftKey={inlineSecret} disabled={busy} />
          </div>
          <Toggle
            label="接受图片输入"
            checked={!!form.data.supports_image}
            set={(value) => set('supports_image', value)}
          />
          <Toggle
            label="接受 PDF 输入"
            checked={!!form.data.supports_pdf}
            set={(value) => set('supports_pdf', value)}
          />
        </section>
      )}
      {form.kind === 'cli' && (
        <div className="fields configuration">
          {field('程序入口', 'entry', { required: true, hint: '位于部署 CLI 目录内的入口。' })}
          {field('已安装版本', 'software_version', { required: true })}
          <Field label="配套 Skill">
            <RefSelect
              value={keyForRef(getRef(form.data.skill))}
              onChange={(value) => set('skill', value ? parseRef(value) : null)}
              options={catalog?.skill ?? []}
              optional
            />
          </Field>
        </div>
      )}
      {form.kind === 'skill' && (
        <div className="fields configuration">
          {!tenant && (
            <div className="wide">
              <Toggle
                label="CLI 配套 Skill"
                checked={!!form.data.cli_only}
                set={(value) => set('cli_only', value)}
                hint="通过 CLI 绑定提供给 Agent。"
              />
            </div>
          )}
          {!tenant && !!form.data.cli_only && (
            <div className="installed-skill wide">
              <Field label="安装目录标识">
                <input
                  value={installedDirectory}
                  onChange={(event) => setInstalledDirectory(event.target.value)}
                  placeholder="lark-cli"
                />
              </Field>
              <button
                type="button"
                className="secondary"
                disabled={busy || !installedDirectory.trim()}
                onClick={previewInstalled}
              >
                <Upload size={16} />
                导入已安装 Skill
              </button>
            </div>
          )}
          {!form.data.cli_only && (
            <div className="field wide">
              <span>上传并预览 Skill</span>
              <label className="secondary upload-btn">
                <Upload size={16} />
                选择 SKILL.md 或 ZIP
                <input
                  type="file"
                  accept=".md,.zip"
                  disabled={busy}
                  onChange={(event) => {
                    if (event.target.files?.[0]) void preview(event.target.files[0])
                    event.target.value = ''
                  }}
                />
              </label>
            </div>
          )}
          <Field label="GitHub 公开仓库" hint="可粘贴仓库、Skill 目录或 SKILL.md 文件链接。" wide>
            <input
              value={githubRepository}
              onChange={(event) => setGitHubRepository(event.target.value)}
              placeholder="owner/repo"
            />
          </Field>
          <Field label="Git 引用" hint="可填分支、标签或提交 SHA。仅填写仓库时取默认分支。">
            <input value={githubRef} onChange={(event) => setGitHubRef(event.target.value)} placeholder="main" />
          </Field>
          <Field label="Skill 目录" hint="仓库含多个 Skill 时填写目标目录，根目录填 .">
            <input
              value={githubDirectory}
              onChange={(event) => setGitHubDirectory(event.target.value)}
              placeholder="skills/triage"
            />
          </Field>
          <div className="wide">
            <button
              type="button"
              className="secondary"
              disabled={busy || !githubRepository.trim()}
              onClick={previewFromGitHub}
            >
              <Upload size={16} />
              从 GitHub 导入并预览
            </button>
          </div>
          {field('简介', 'description', { wide: true })}
          {skillSource?.commit ? (
            <Field
              label="SKILL.md"
              hint={`${skillSource.repository} · ${skillSource.directory || '.'} · ${skillSource.commit}`}
              wide
            >
              <textarea rows={6} value={textValue(form.data.text)} readOnly />
            </Field>
          ) : memo('SKILL.md', 'text')}
          <RefChecks
            label="CLI 依赖"
            options={catalog?.cli ?? []}
            selected={array<Ref>(form.data.requires_cli)}
            onChange={(next) => set('requires_cli', next)}
          />
          <RefChecks
            label="MCP 依赖"
            options={catalog?.mcp ?? []}
            selected={array<Ref>(form.data.requires_mcp)}
            onChange={(next) => set('requires_mcp', next)}
          />
        </div>
      )}
      {form.kind === 'mcp' && (
        <div className="fields configuration">
          {choice('连接类型', 'mode', [
            ['http', 'Streamable HTTP'],
            ['stdio', 'stdio'],
          ])}
          {credentialInput('服务密钥')}
          {form.data.mode === 'stdio' ? (
            <>
              {field('程序入口', 'command', { required: true })}
              {memo('固定参数', 'args', '一行一个参数。', true)}
              {environmentCredentials('env')}
            </>
          ) : (
            <>
              {field('MCP 端点', 'endpoint', { required: true, type: 'url', wide: true })}
              {mapping('请求头', 'headers', 'JSON 字符串映射。')}
            </>
          )}
          <div className="wide">
            <h3>已发布工具</h3>
            {array<{ name: string }>(form.data.tools).map((tool) => (
              <code className="tag" key={tool.name}>
                {tool.name}
              </code>
            ))}
          </div>
        </div>
      )}
      {form.kind === 'account' && (
        <div className="fields configuration">
          <Field label="关联 CLI">
            <select
              value={textValue(form.data.provider)}
              onChange={(event) => set('provider', event.target.value)}
              required
            >
              <option value="">请选择</option>
              {catalog?.cli?.map((item) => (
                <option key={refKey(item)} value={(item.tenant_id ? 'project:' : 'platform:') + item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </Field>
          {field('账号归属', 'owner', { hint: '个人账号填应用 ID/用户 ID。服务账号留空。' })}
          <Field label="过期时间">
            <input
              type="datetime-local"
              value={localDateInput(form.data.expires_at)}
              onChange={(event) => set('expires_at', event.target.value)}
            />
          </Field>
          {environmentCredentials('secret_env')}
        </div>
      )}
      {form.kind === 'feishu' && (
        <div className="fields configuration">
          {field('飞书 App ID', 'app_id', { required: true })}
          {credentialInput('直接填写 App Secret', true)}
          <small className="wide">机器人配置同时提供一个同名的飞书 CLI 应用账号，可在 Agent 中选择。</small>
          {deselectable('绑定 Agent', 'agent_id', catalog?.agent ?? [])}
          {choice('群聊触发方式', 'group_mode', [
            ['mention', '仅 @ 机器人'],
            ['all', '接收全部消息'],
          ])}
          {memo('群聊指令操作人', 'group_operators', '一行一个飞书 open_id。', true)}
          <div className="wide options">
            {['/new', '/compact'].map((command) => {
              const commands = array<string>(form.data.enabled_commands ?? ['/new', '/compact'])
              return (
                <Toggle
                  key={command}
                  label={command}
                  checked={commands.includes(command)}
                  set={(value) =>
                    set(
                      'enabled_commands',
                      value ? [...commands, command] : commands.filter((item) => item !== command),
                    )
                  }
                />
              )
            })}
          </div>
        </div>
      )}
      {error && <Notice message={error} />}
      {success && <Notice message={success} success />}
      {check && <pre className="payload">{json(check)}</pre>}
      {form.kind === 'mcp' && Array.isArray(check?.tools) && (
        <button
          type="button"
          className="secondary"
          onClick={() => {
            set('tools', check.tools)
            setCheck(undefined)
            setSuccess('工具已载入，请保存配置。')
          }}
        >
          载入发现的工具
        </button>
      )}
      <div className="form-footer">
        <button type="button" className="secondary" onClick={onClose}>
          返回
        </button>
        {form.version > 0 && ['cli', 'mcp', 'skill'].includes(form.kind) && (
          <button type="button" className="secondary" disabled={busy} onClick={validate}>
            <FlaskConical size={16} />
            检查已保存配置
          </button>
        )}
        <button type="submit" className="primary" disabled={busy}>
          {busy ? '处理中…' : '保存'}
        </button>
      </div>
    </form>
  )
}

function localDateInput(value: unknown) {
  const text = textValue(value)
  if (!text || !text.endsWith('Z')) return text
  const date = new Date(text)
  date.setMinutes(date.getMinutes() - date.getTimezoneOffset())
  return date.toISOString().slice(0, 16)
}

function catalogKinds(kind: Kind): Kind[] {
  switch (kind) {
    case 'agent':
      return ['model', 'skill', 'cli', 'mcp', 'account']
    case 'cli':
      return ['skill']
    case 'skill':
      return ['cli', 'mcp']
    case 'account':
      return ['cli']
    case 'feishu':
      return ['agent']
    default:
      return []
  }
}

async function loadCatalog(tenant: string, kinds: Kind[]): Promise<Catalog> {
  const entries = await Promise.all(
    kinds.map(async (kind) => {
      const publicKind = ['model', 'skill', 'cli'].includes(kind)
      if (!tenant && !publicKind) return [kind, []]
      const [local, shared] = await Promise.all([
        resources(tenant, kind),
        tenant && publicKind ? resources('', kind) : [],
      ])
      return [kind, local.concat(shared)]
    }),
  )
  return Object.fromEntries(entries)
}

function RefChecks({
  label,
  options,
  selected,
  onChange,
}: {
  label: string
  options: Resource[]
  selected: Ref[]
  onChange: (value: Ref[]) => void
}) {
  const unavailable = selected.filter((ref) => !options.some((item) => refKey(item) === keyForRef(ref)))
  if (!options.length && !unavailable.length) return null
  return (
    <fieldset className="checkset wide">
      <legend>{label}</legend>
      <div className="options">
        {options.map((item) => {
          const id = refKey(item)
          return (
            <Toggle
              key={id}
              label={item.name + (item.tenant_id ? ' · 项目' : ' · 公共')}
              checked={selected.some((ref) => keyForRef(ref) === id)}
              set={(value) =>
                onChange(
                  value ? [...selected, parseRef(id)] : selected.filter((ref) => keyForRef(ref) !== id),
                )
              }
            />
          )
        })}
        {unavailable.map((ref) => (
          <Toggle
            key={keyForRef(ref)}
            label={ref.id + ' · 不可用'}
            checked
            set={() => onChange(selected.filter((item) => keyForRef(item) !== keyForRef(ref)))}
          />
        ))}
      </div>
    </fieldset>
  )
}

function AgentEditor({
  resource,
  onSave,
  onBack,
  onTry,
  onDelete,
}: {
  resource: Resource
  onSave: (saved: Resource) => void
  onBack: () => void
  onTry: (id: string) => void
  onDelete: () => void
}) {
  const [form, setForm] = useState(resource)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [check, setCheck] = useState('')
  const { data: catalog, error: catalogError } = useResourceData(
    () => loadCatalog(form.tenant_id, catalogKinds('agent')),
    [form.tenant_id],
  )
  const modelRef = keyForRef(getRef(form.data.model))
  const model = catalog?.model?.find((item) => refKey(item) === modelRef)
  const providerWindow = Math.min(2000000, Number(model?.data.context_window || 2000000))
  const policy = {
    ...agentPolicy(providerWindow),
    ...(form.data.policy as Partial<ReturnType<typeof agentPolicy>>),
  }
  const set = (key: string, value: unknown) =>
    setForm((previous) => ({ ...previous, data: { ...previous.data, [key]: value } }))
  const change = (update: Partial<Resource>) => setForm((previous) => ({ ...previous, ...update }))
  const policies = [
    ['max_context', '上下文上限（token）', 285, providerWindow],
    ['max_output', '最大输出（token）', 1, Math.max(1, policy.max_context - 284)],
    ['max_model_calls', '模型调用上限', 1, 100],
    ['max_tool_calls', '工具调用上限', 1, 200],
    ['max_seconds', '运行时间上限（秒）', 1, 86400],
    ['compact_at_percent', '自动压缩阈值（%）', 1, 100],
    ['max_compactions', '每次任务压缩上限', 1, 10],
  ] as const
  const bindings = (kind: 'cli' | 'mcp') => array<Binding>(form.data[kind])
  function setBindings(kind: 'cli' | 'mcp', index: number, value?: Binding) {
    const list = bindings(kind)
    set(
      kind,
      value
        ? list.map((item, position) => (position === index ? value : item))
        : list.filter((_item, position) => position !== index),
    )
  }
  async function save(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    setCheck('')
    try {
      onSave(await saveResource({ ...form, data: { ...form.data, policy } }))
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  async function validate() {
    setBusy(true)
    setError('')
    setCheck('')
    try {
      await checkResource(resource)
      setCheck('已保存配置检查通过')
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="agent-editor form-stack" onSubmit={save}>
      <div>
        <button type="button" className="text-button" onClick={onBack}>
          <ArrowLeft size={16} />
          返回 Agent
        </button>
      </div>
      <PageHeading
        title={resource.version ? resource.name : '新建 Agent'}
        description={resource.version ? resource.id : '配置基础模型、运行预算和能力。'}
        actions={
          <>
            {resource.version > 0 && (
              <button type="button" disabled={busy} className="secondary" onClick={validate}>
                <FlaskConical size={16} />
                测试配置
              </button>
            )}
            {resource.version > 0 && resource.enabled && (
              <button type="button" className="secondary" onClick={() => onTry(resource.id)}>
                试跑
                <ArrowUpRight size={16} />
              </button>
            )}
            {resource.version > 0 && (
              <button className="text-button danger-text" type="button" disabled={busy} onClick={onDelete}>
                <Trash2 size={16} />
                删除
              </button>
            )}
            <button className="primary" type="submit" disabled={busy}>
              保存 Agent
            </button>
          </>
        }
      />
      {error && <Notice message={error} />}
      {catalogError && <Notice message={catalogError} />}
      {check && <Notice message={check} success />}
      <Panel title="基本信息">
        <div className="fields">
          <Field label="名称">
            <input required value={form.name} onChange={(event) => change({ name: event.target.value })} />
          </Field>
          <Field label="标识">
            <input
              required
              pattern="[A-Za-z0-9_.\-]+"
              disabled={!!form.version}
              value={form.id}
              onChange={(event) => change({ id: event.target.value })}
            />
          </Field>
          <Field label="系统提示词" wide>
            <textarea
              rows={5}
              value={textValue(form.data.prompt)}
              onChange={(event) => set('prompt', event.target.value)}
            />
          </Field>
          <Toggle label="启用 Agent" checked={form.enabled} set={(enabled) => change({ enabled })} />
        </div>
      </Panel>
      <Panel title="模型与运行策略" detail="上下文上限受所选模型窗口约束。">
        <div className="fields">
          <Field label="主模型">
            <RefSelect
              value={modelRef}
              onChange={(value) => {
                const selected = catalog?.model?.find((item) => refKey(item) === value)
                const window = Number(selected?.data.context_window || 32768)
                const maxContext = Math.max(1, Math.min(policy.max_context, window))
                setForm((previous) => ({
                  ...previous,
                  data: {
                    ...previous.data,
                    model: value ? parseRef(value) : null,
                    policy: {
                      ...policy,
                      max_context: maxContext,
                      max_output: Math.max(1, Math.min(policy.max_output, maxContext - 284)),
                    },
                  },
                }))
              }}
              options={catalog?.model ?? []}
            />
          </Field>
          <Field label="摘要模型">
            <RefSelect
              value={keyForRef(getRef(form.data.summary_model))}
              onChange={(value) => set('summary_model', value ? parseRef(value) : null)}
              options={catalog?.model ?? []}
              optional
              placeholder="沿用主模型"
            />
          </Field>
        </div>
        <div className="fields policy-fields">
          {policies.map(([key, title, min, max]) => (
            <Field key={key} label={title}>
              <input
                type="number"
                min={min}
                max={max}
                required
                value={Number.isFinite(policy[key]) ? policy[key] : ''}
                onChange={(event) => set('policy', { ...policy, [key]: event.target.valueAsNumber })}
              />
            </Field>
          ))}
        </div>
      </Panel>
      <Panel title="可用能力">
        <Toggle label="启用 Shell 与脚本" checked={!!form.data.shell} set={(value) => set('shell', value)} />
        <RefChecks
          label="Skill"
          options={catalog?.skill?.filter((item) => !item.data.cli_only) ?? []}
          selected={array<Ref>(form.data.skills)}
          onChange={(next) => set('skills', next)}
        />
        {(['cli', 'mcp'] as const).map((kind) => (
          <fieldset key={kind} className="checkset">
            <legend>{kindNames[kind]} 绑定</legend>
            {bindings(kind).map((binding, index) => {
              const options = catalog?.[kind] ?? []
              const source = options.find((item) => refKey(item) === keyForRef(binding.ref))
              const sourceTools = array<{ name: string; remote_name?: string }>(source?.data.tools).map(
                (tool) => tool.remote_name || tool.name,
              )
              const accounts =
                catalog?.account?.filter(
                  (item) =>
                    !item.data.owner &&
                    !item.data.managed &&
                    item.data.provider === (source?.tenant_id ? 'project:' : 'platform:') + binding.ref.id,
                ) ?? []
              return (
                <div className="binding" key={index}>
                  <div className="fields">
                    <Field label={kindNames[kind]}>
                      <RefSelect
                        value={binding.ref.id ? keyForRef(binding.ref) : ''}
                        options={options}
                        onChange={(value) =>
                          setBindings(kind, index, {
                            ref: parseRef(value),
                            ...(kind === 'cli' ? { mode: 'none' } : { tools: [] }),
                          })
                        }
                      />
                    </Field>
                    {kind === 'cli' && (
                      <>
                        <Field label="执行身份">
                          <select
                            value={binding.mode || 'none'}
                            onChange={(event) =>
                              setBindings(kind, index, {
                                ...binding,
                                mode: event.target.value,
                                account: undefined,
                              })
                            }
                          >
                            <option value="none">无需账号</option>
                            <option value="service">服务账号</option>
                            <option value="personal">个人账号</option>
                          </select>
                        </Field>
                        {binding.mode === 'service' && (
                          <Field label="服务账号">
                            <select
                              required
                              value={binding.account || ''}
                              onChange={(event) =>
                                setBindings(kind, index, { ...binding, account: event.target.value })
                              }
                            >
                              <option value="">请选择</option>
                              {accounts.map((account) => (
                                <option key={account.id} value={account.id}>
                                  {account.name}
                                </option>
                              ))}
                            </select>
                          </Field>
                        )}
                        {binding.ref.id && (
                          <Field label="后台定时任务账号" hint="用于后台创建的计划及其试运行。">
                            <select
                              value={binding.background_account || ''}
                              onChange={(event) =>
                                setBindings(kind, index, { ...binding, background_account: event.target.value || undefined })
                              }
                            >
                              <option value="">沿用执行身份</option>
                              {binding.background_account && !accounts.some((account) => account.id === binding.background_account) && (
                                <option value={binding.background_account} disabled>{binding.background_account}（不可用）</option>
                              )}
                              {accounts.map((account) => (
                                <option key={account.id} value={account.id} disabled={!account.enabled}>
                                  {account.name}{account.enabled ? '' : '（已停用）'}
                                </option>
                              ))}
                            </select>
                          </Field>
                        )}
                      </>
                    )}
                    {kind === 'mcp' && (
                      <div className="wide">
                        <strong>授权工具</strong>
                        <div className="options">
                          {sourceTools.length ? (
                            sourceTools.map((tool) => (
                              <Toggle
                                key={tool}
                                label={tool}
                                checked={binding.tools?.includes(tool) ?? false}
                                set={(enabled) => {
                                  const names = binding.tools ?? []
                                  setBindings(kind, index, {
                                    ...binding,
                                    tools: enabled ? [...names, tool] : names.filter((name) => name !== tool),
                                  })
                                }}
                              />
                            ))
                          ) : (
                            <small>请先在项目资源中发现并保存 MCP 工具。</small>
                          )}
                        </div>
                      </div>
                    )}
                  </div>
                  <button
                    type="button"
                    className="icon-btn"
                    aria-label="移除绑定"
                    onClick={() => setBindings(kind, index)}
                  >
                    <X size={16} />
                  </button>
                </div>
              )
            })}
            <button
              type="button"
              className="secondary"
              onClick={() =>
                set(kind, [
                  ...bindings(kind),
                  {
                    ref: { scope: 'project', id: '' },
                    ...(kind === 'cli' ? { mode: 'none' } : { tools: [] }),
                  },
                ])
              }
            >
              <Plus size={15} />
              添加{kindNames[kind]}绑定
            </button>
          </fieldset>
        ))}
      </Panel>
    </form>
  )
}

type Delivery = {
  ID: string
  BindingID: string
  MessageID: string
  Kind: string
  State: string
  Attempts: number
  LastError?: string
}
function Deliveries({ tenant }: { tenant: string }) {
  const list = useResourceData(
    () => api<{ items: Delivery[] }>('/deliveries' + params({ tenant_id: tenant })),
    [tenant],
  )
  const [retrying, setRetrying] = useState('')
  const [error, setError] = useState('')
  async function retry(id: string) {
    setRetrying(id)
    setError('')
    try {
      await retryDelivery(tenant, id)
      list.reload()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setRetrying('')
    }
  }
  return (
    <section className="surface recent">
      <header className="section-header">
        <h2>飞书投递记录</h2>
        <button className="text-button" onClick={list.reload}>
          <RefreshCw size={15} />
          刷新
        </button>
      </header>
      {(error || list.error) && <Notice message={error || list.error} />}
      {!list.data && !list.error && <Loading />}
      {list.data &&
        (list.data.items.length ? (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>机器人</th>
                  <th>消息标识</th>
                  <th>类型</th>
                  <th>状态</th>
                  <th>尝试次数</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {list.data.items.map((item) => (
                  <tr key={item.ID}>
                    <td>{item.BindingID}</td>
                    <td>
                      <code>{item.MessageID}</code>
                    </td>
                    <td>{item.Kind === 'processing_reaction' ? '处理中回执' : '消息回复'}</td>
                    <td>
                      <Status value={item.State} />
                      {item.LastError && <small className="muted">{item.LastError}</small>}
                    </td>
                    <td>{item.Attempts}</td>
                    <td>
                      {item.State === 'failed' && (
                        <button
                          type="button"
                          className="text-button"
                          disabled={!!retrying}
                          onClick={() => void retry(item.ID)}
                        >
                          {retrying === item.ID ? '提交中…' : '重试投递'}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <Empty title="暂无投递记录" />
        ))}
    </section>
  )
}
