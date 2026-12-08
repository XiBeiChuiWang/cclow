import { useEffect, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  Bot,
  Box,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  CircleAlert,
  Folder,
  Gauge,
  KeyRound,
  Layers3,
  LockKeyhole,
  LogOut,
  Menu,
  MessageSquareText,
  Radio,
  Settings,
  Terminal,
  UsersRound,
  X,
} from 'lucide-react'
import { APIError, api, dateTime, errorText, resources, setCSRF } from './api'
import type { Resource } from './api'
import { ResourceArea } from './Resources'
import { Keys, Runs, listRuns } from './Runs'
import { Schedules } from './Schedules'
import { Empty, Field, Loading, Notice, PageHeading, Status, useResourceData } from './ui'
import { Users } from './Users'
import { Workbench } from './Workbench'

const navigation = [
  { id: 'projects', label: '管理项目', icon: Folder, group: 'platform' },
  { id: 'platform', label: '公共资源', icon: Layers3, group: 'platform' },
  { id: 'overview', label: '项目概览', icon: Gauge, group: 'project' },
  { id: 'agents', label: 'Agent', icon: Bot, group: 'project' },
  { id: 'project', label: '项目资源', icon: Box, group: 'project' },
  { id: 'users', label: '项目用户', icon: UsersRound, group: 'project' },
  { id: 'workbench', label: '调试工作台', icon: Terminal, group: 'execution' },
  { id: 'runs', label: '运行记录', icon: Activity, group: 'execution' },
  { id: 'schedules', label: '定时任务', icon: CalendarClock, group: 'execution' },
  { id: 'access', label: '飞书机器人', icon: Radio, group: 'access' },
  { id: 'keys', label: '应用凭证', icon: KeyRound, group: 'access' },
  { id: 'settings', label: '项目设置', icon: Settings, group: 'access' },
] as const
type Page = (typeof navigation)[number]['id']
const groupNames = {
  platform: '平台管理',
  project: '项目管理',
  execution: '调试与运行',
  access: '接入与设置',
}
const groupIDs = Object.keys(groupNames) as (keyof typeof groupNames)[]

function locationData() {
  const [pathname, query] = window.location.hash.replace(/^#\/?/, '').split('?')
  const page = navigation.find((item) => item.id === pathname)?.id ?? 'overview'
  return { page, query: new URLSearchParams(query) }
}
function go(page: Page, entity?: string, conversation?: string) {
  const search = new URLSearchParams()
  if (entity) search.set('id', entity)
  if (conversation) search.set('conversation', conversation)
  window.location.hash = '#/' + page + (search.size ? '?' + search.toString() : '')
}

export function App() {
  const [authentication, setAuthentication] = useState<'loading' | 'anonymous' | 'signedIn'>('loading')
  const [error, setError] = useState('')
  function refresh() {
    setAuthentication('loading')
    setError('')
    api<{ csrf_token: string }>('/session')
      .then((result) => {
        setCSRF(result.csrf_token)
        setAuthentication('signedIn')
      })
      .catch((err: unknown) => {
        if (!(err instanceof APIError) || err.status !== 401) setError(errorText(err))
        setAuthentication('anonymous')
      })
  }
  useEffect(() => {
    refresh()
  }, [])
  useEffect(() => {
    const expire = () => {
      setCSRF('')
      setAuthentication('anonymous')
      setError('管理会话已过期，请重新登录。')
    }
    window.addEventListener('cclow-session-expired', expire)
    return () => window.removeEventListener('cclow-session-expired', expire)
  }, [])
  async function login(username: string, password: string) {
    const result = await api<{ csrf_token: string }>('/session', 'POST', { username, password })
    setCSRF(result.csrf_token)
    setError('')
    setAuthentication('signedIn')
  }
  async function logout() {
    try {
      await api('/session', 'DELETE')
      setCSRF('')
      setAuthentication('anonymous')
    } catch (err) {
      setError(errorText(err))
    }
  }
  if (authentication === 'loading')
    return (
      <main className="loading-screen">
        <Loading />
      </main>
    )
  if (authentication === 'anonymous') return <Login login={login} initialError={error} />
  return <Console logout={logout} error={error} />
}

function Brand({ children }: { children?: ReactNode }) {
  return (
    <div className="brand">
      <span className="brand-mark">
        <Layers3 size={21} strokeWidth={2.2} />
      </span>
      <div>
        <strong>cclow</strong>
        {children}
      </div>
    </div>
  )
}

function Login({
  login,
  initialError,
}: {
  login: (username: string, password: string) => Promise<void>
  initialError: string
}) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      await login(username, password)
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <main className="login">
      <section className="login-aside">
        <Brand />
        <div className="login-intro">
          <span className="login-emblem">
            <Layers3 size={35} strokeWidth={1.5} />
          </span>
          <h1>
            cclow
            <br />
            管理控制台
          </h1>
          <p>配置项目的 Agent、模型和工具，调试对话并查看运行记录。</p>
        </div>
        <div className="login-footer">
          <LockKeyhole size={16} />
          平台管理员入口
        </div>
      </section>
      <section className="login-main">
        <form className="login-form form-stack" onSubmit={submit}>
          <header>
            <h2>管理员登录</h2>
            <p>使用部署时配置的管理员账号。</p>
          </header>
          <Field label="账号">
            <input
              autoComplete="username"
              autoFocus
              value={username}
              required
              onChange={(event) => setUsername(event.target.value)}
            />
          </Field>
          <Field label="密码">
            <input
              autoComplete="current-password"
              type="password"
              value={password}
              required
              onChange={(event) => setPassword(event.target.value)}
            />
          </Field>
          {(error || initialError) && <Notice message={error || initialError} />}
          <button className="primary" type="submit" disabled={busy}>
            {busy ? '正在登录…' : '登录'}
            <ArrowRight size={17} />
          </button>
        </form>
      </section>
    </main>
  )
}

function Console({ logout, error }: { logout: () => void; error: string }) {
  const [route, setRoute] = useState(locationData)
  const [mobile, setMobile] = useState(false)
  const [tenant, setTenant] = useState(() => localStorage.getItem('agent-core-selected-project') || '')
  const projects = useResourceData(() => resources('', 'tenant'), [])
  const current =
    projects.data?.find((item) => item.id === tenant) ??
    projects.data?.find((item) => item.enabled) ??
    projects.data?.[0]
  const page = route.page
  const entity = route.query.get('id') || ''
  const nav = navigation.find((item) => item.id === page)!
  const platform = nav.group === 'platform'
  const selected = current?.id || ''
  useEffect(() => {
    const onRoute = () => {
      setRoute(locationData())
      setMobile(false)
    }
    window.addEventListener('hashchange', onRoute)
    return () => window.removeEventListener('hashchange', onRoute)
  }, [])
  function selectProject(id: string) {
    setTenant(id)
    localStorage.setItem('agent-core-selected-project', id)
    go('overview')
    setMobile(false)
  }
  function navigate(next: Page, item?: string, conversation?: string) {
    go(next, item, conversation)
    setMobile(false)
  }
  let body: ReactNode
  if (platform) {
    body = (
      <ResourceArea
        key={page}
        area={page as 'platform' | 'projects'}
        tenant=""
        agent=""
        onAgent={() => undefined}
        onTry={() => undefined}
        onProject={selectProject}
        onSaved={projects.reload}
      />
    )
  } else if (!selected) {
    body = projects.error ? (
      <Notice message={projects.error} />
    ) : !projects.data ? (
      <Loading />
    ) : (
      <>
        <PageHeading title="开始管理项目" />
        <section className="surface">
          <Empty
            title="还没有项目"
            description="创建一个项目后即可配置 Agent 并在工作台试跑。"
            action={
              <button className="primary" onClick={() => navigate('projects')}>
                管理项目
                <ArrowRight size={17} />
              </button>
            }
          />
        </section>
      </>
    )
  } else if (page === 'overview') {
    body = <Overview key={selected} tenant={current!} navigate={navigate} />
  } else if (page === 'workbench') {
    body = (
      <Workbench
        key={selected + ':' + entity}
        tenant={selected}
        preset={entity}
        onRuns={(id) => navigate('runs', id)}
      />
    )
  } else if (page === 'runs') {
    const conversation = route.query.get('conversation') || ''
    body = (
      <Runs
        key={selected}
        tenant={selected}
        selected={entity}
        conversation={conversation}
        onSelect={(id) => navigate('runs', id, conversation)}
        onConversation={(id) => navigate('runs', undefined, id)}
      />
    )
  } else if (page === 'schedules') {
    body = (
      <Schedules
        key={selected}
        tenant={selected}
        selected={entity}
        onSelect={(id) => navigate('schedules', id)}
        onRun={(id) => navigate('runs', id)}
      />
    )
  } else if (page === 'users') {
    body = <Users key={selected} tenant={selected} selected={entity} onSelect={(id) => navigate('users', id)} />
  } else if (page === 'keys') {
    body = <Keys key={selected} tenant={selected} />
  } else {
    body = (
      <ResourceArea
        key={selected + ':' + page}
        area={page}
        tenant={selected}
        agent={entity}
        onAgent={(id) => navigate('agents', id)}
        onTry={(id) => navigate('workbench', id)}
        onProject={selectProject}
        onSaved={page === 'settings' ? projects.reload : undefined}
      />
    )
  }
  return (
    <div className="app-layout">
      {mobile && <button className="nav-scrim" aria-label="关闭导航" onClick={() => setMobile(false)} />}
      <aside className={`sidebar ${mobile ? 'open' : ''}`}>
        <div className="sidebar-header">
          <Brand />
          <button className="icon-btn close-nav" aria-label="关闭导航" onClick={() => setMobile(false)}>
            <X size={19} />
          </button>
        </div>
        <nav className="sidebar-nav" aria-label="控制台导航">
          {groupIDs.map((group) => (
            <section className="nav-group" key={group}>
              {group === 'project' && (
                <div className="project-select">
                  <span className="project-avatar">
                    {current ? (current.name || current.id).slice(0, 1).toUpperCase() : <Folder size={16} />}
                  </span>
                  <div className="project-select-field">
                    <label htmlFor="project-select">当前项目</label>
                    <select id="project-select" value={selected} onChange={(event) => selectProject(event.target.value)}>
                      {!selected && <option value="">选择项目</option>}
                      {projects.data?.map((item) => (
                        <option key={item.id} value={item.id}>
                          {item.name || item.id}
                        </option>
                      ))}
                    </select>
                  </div>
                  <ChevronDown size={14} className="project-chevron" />
                </div>
              )}
              <p>{groupNames[group]}</p>
              {navigation
                .filter((item) => item.group === group)
                .map((item) => (
                  <a
                    key={item.id}
                    href={'#/' + item.id}
                    aria-current={page === item.id ? 'page' : undefined}
                    className={page === item.id ? 'active' : ''}
                  >
                    <item.icon size={17} />
                    <span>{item.label}</span>
                  </a>
                ))}
            </section>
          ))}
        </nav>
        <footer className="sidebar-footer">
          <span className="identity">管</span>
          <div>
            <strong>平台管理员</strong>
          </div>
          <button className="icon-btn" aria-label="退出登录" title="退出登录" onClick={logout}>
            <LogOut size={17} />
          </button>
        </footer>
      </aside>
      <div className="main-frame">
        <header className="top-bar">
          <button className="icon-btn open-nav" aria-label="打开导航" onClick={() => setMobile(true)}>
            <Menu size={20} />
          </button>
          <div className="breadcrumbs">
            <span>{platform ? '平台管理' : current?.name || '项目管理'}</span>
            <ChevronRight size={14} />
            <strong>{nav.label}</strong>
          </div>
          <span className="top-role">
            <LockKeyhole size={14} />
            管理控制台
          </span>
        </header>
        <main className="main-content">
          {error && <Notice message={error} />}
          {body}
        </main>
      </div>
    </div>
  )
}

function Overview({
  tenant,
  navigate,
}: {
  tenant: Resource
  navigate: (page: Page, entity?: string) => void
}) {
  const core = useResourceData(async () => {
    const [agents, models, bots, runs] = await Promise.all([
      resources(tenant.id, 'agent'),
      resources(tenant.id, 'model'),
      resources(tenant.id, 'feishu'),
      listRuns(tenant.id),
    ])
    return { agents, models, bots, runs }
  }, [tenant.id])
  const data = core.data
  const needsAttention = data?.runs.filter((item) => item.status === 'needs_attention') ?? []
  const metrics = [
    {
      label: '已启用的 Agent',
      value: data?.agents.filter((item) => item.enabled).length,
      icon: Bot,
      tone: 'violet',
      page: 'agents',
    },
    {
      label: '已启用的项目模型',
      value: data?.models.filter((item) => item.enabled).length,
      icon: Box,
      tone: 'blue',
      page: 'project',
    },
    { label: '飞书机器人', value: data?.bots.length, icon: Radio, tone: 'green', page: 'access' },
    {
      label: '待人工确认',
      value: data ? needsAttention.length : undefined,
      icon: CircleAlert,
      tone: 'amber',
      page: 'runs',
    },
  ] as const
  return (
    <>
      <PageHeading
        title="项目概览"
        description={tenant.name || tenant.id}
        actions={
          <button className="primary" onClick={() => navigate('workbench')}>
            <Terminal size={17} />
            打开工作台
          </button>
        }
      />
      <section className="hero">
        <div className="hero-art" aria-hidden="true">
          <div />
          <div />
          <div />
          <Layers3 size={75} strokeWidth={1.1} />
        </div>
        <div>
          <h2>{tenant.name || tenant.id}</h2>
          <div className="hero-meta">
            <code>{tenant.id}</code>
            <Status value={tenant.enabled ? 'enabled' : 'disabled'} />
          </div>
          <div className="hero-links">
            <button onClick={() => navigate('agents')}>
              配置 Agent
              <ArrowRight size={16} />
            </button>
            <button onClick={() => navigate('access')}>
              管理飞书接入
              <ArrowUpRight size={16} />
            </button>
          </div>
        </div>
      </section>
      {core.error && <Notice message={core.error} />}
      <section className="metrics" aria-label="项目运行概况">
        {metrics.map((metric) => (
          <button key={metric.label} className="metric" onClick={() => navigate(metric.page)}>
            <span className={`card-icon ${metric.tone}`}>
              <metric.icon size={18} />
            </span>
            <div>
              <strong>{metric.value ?? '—'}</strong>
              <span>{metric.label}</span>
            </div>
            <ArrowUpRight size={15} className="metric-arrow" />
          </button>
        ))}
      </section>
      <section className="surface recent">
        <header className="section-header">
          <div>
            <h2>最近运行</h2>
            <p>查看任务结果或处理未知工具结果。</p>
          </div>
          <button className="text-button" onClick={() => navigate('runs')}>
            查看全部
            <ArrowRight size={16} />
          </button>
        </header>
        {data &&
          (data.runs.length ? (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>任务</th>
                    <th>Agent</th>
                    <th>状态</th>
                    <th>时间</th>
                  </tr>
                </thead>
                <tbody>
                  {data.runs.slice(0, 6).map((item) => (
                    <tr key={item.run_id}>
                      <td>
                        <button
                          className="text-button truncate"
                          onClick={() => navigate('runs', item.run_id)}
                        >
                          {item.input?.text || item.run_id}
                        </button>
                      </td>
                      <td>{item.agent_id}</td>
                      <td>
                        <Status value={item.status} />
                      </td>
                      <td>{dateTime(item.created_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <Empty
              title="暂无运行记录"
              description="在工作台发送消息，试跑记录会出现在这里。"
              action={
                <button className="secondary" onClick={() => navigate('workbench')}>
                  <MessageSquareText size={16} />
                  开始调试
                </button>
              }
            />
          ))}
        {!data && !core.error && <Loading />}
      </section>
    </>
  )
}
