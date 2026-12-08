import { useRef, useState } from 'react'
import type { AriaAttributes, FormEvent } from 'react'
import { ArrowLeft, CalendarClock, Pencil, Play, Plus, RefreshCw, Trash2 } from 'lucide-react'
import {
  APIError,
  dateTime,
  deleteSchedule,
  errorText,
  listProjectUsers,
  listScheduleFirings,
  listSchedules,
  makeKey,
  previewSchedule,
  resources,
  retryDelivery,
  runSchedule,
  saveSchedule,
} from './api'
import type { ProjectUser, Resource, Schedule, ScheduleDelivery, ScheduleInput } from './api'
import { scheduleCron, scheduleTiming } from './console'
import { feishuRecipients, scheduleCreatorLabel } from './userLabels'
import type { ScheduleFrequency } from './console'
import { Drawer, Empty, Field, LinkButton, Loading, Notice, PageHeading, Status, Toggle, useResourceData } from './ui'

const weekdays = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
const pauseReasons: Record<string, string> = {
  user_disabled: '项目用户已停用',
  authorization_revoked: '个人 CLI 授权已撤销',
  authorization_required: '需要个人 CLI 授权',
  binding_unavailable: '飞书机器人不可用',
}

function newSchedule(tenant: string): ScheduleInput {
  return {
    tenant_id: tenant,
    agent_id: '',
    name: '',
    instructions: '',
    cron: '0 9 * * *',
    timezone: 'Asia/Shanghai',
    enabled: false,
  }
}

export function Schedules({
  tenant,
  selected,
  onSelect,
  onRun,
}: {
  tenant: string
  selected: string
  onSelect: (id: string) => void
  onRun: (id: string) => void
}) {
  const list = useResourceData(() => listSchedules(tenant), [tenant])
  const agents = useResourceData(() => resources(tenant, 'agent'), [tenant])
  const users = useResourceData(() => listProjectUsers(tenant), [tenant])
  const [editing, setEditing] = useState<ScheduleInput>()
  const [deleting, setDeleting] = useState<Schedule>()
  const [pending, setPending] = useState<{ id: string; action: 'toggle' | 'trial' }>()
  const [notice, setNotice] = useState<{ message: string; success: boolean; id?: string }>()
  const [historyRevision, setHistoryRevision] = useState(0)
  const retryKeys = useRef(new Map<string, string>())
  const current = list.data?.find((schedule) => schedule.id === selected)
  const startNew = () => setEditing(newSchedule(tenant))

  function store(saved: Schedule) {
    list.setData((previous = []) =>
      previous.some((item) => item.id === saved.id)
        ? previous.map((item) => item.id === saved.id ? saved : item)
        : [...previous, saved],
    )
  }

  function select(id: string) {
    setNotice(undefined)
    onSelect(id)
  }

  async function toggle(schedule: Schedule) {
    setPending({ id: schedule.id, action: 'toggle' })
    setNotice(undefined)
    try {
      store(await saveSchedule({ ...schedule, enabled: !schedule.enabled }))
    } catch (err) {
      setNotice({ message: errorText(err), success: false })
    } finally {
      setPending(undefined)
    }
  }

  async function trial(schedule: Schedule) {
    setNotice(undefined)
    if (schedule.id !== selected) onSelect(schedule.id)
    setPending({ id: schedule.id, action: 'trial' })
    const key = retryKeys.current.get(schedule.id) ?? makeKey()
    retryKeys.current.set(schedule.id, key)
    try {
      const firing = await runSchedule(tenant, schedule.id, key)
      retryKeys.current.delete(schedule.id)
      setHistoryRevision((revision) => revision + 1)
      setNotice({
        message: firing.status === 'skipped' ? '试运行已跳过，请查看触发记录。' : '已提交试运行。',
        success: firing.status !== 'skipped',
        id: schedule.id,
      })
    } catch (err) {
      if (err instanceof APIError && err.status < 500) retryKeys.current.delete(schedule.id)
      setNotice({ message: errorText(err), success: false, id: schedule.id })
    } finally {
      setPending(undefined)
    }
  }

  function trialButton(schedule: Schedule, style: 'primary' | 'text-button') {
    const trialing = pending?.id === schedule.id && pending.action === 'trial'
    return (
      <button
        className={style}
        disabled={!!pending}
        title={schedule.delivery ? '试运行也会按投递配置发送飞书卡片' : '试运行结果可在后台查看'}
        onClick={() => void trial(schedule)}
      >
        <Play size={style === 'primary' ? 16 : 14} />
        {trialing ? '提交中…' : '试运行'}
      </button>
    )
  }

  function toggleButton(schedule: Schedule, style: 'secondary' | 'text-button') {
    const toggling = pending?.id === schedule.id && pending.action === 'toggle'
    const label = schedule.personal ? '暂停任务' : schedule.enabled ? '停用' : '启用'
    return (
      <button type="button" className={style} disabled={!!pending} onClick={() => void toggle(schedule)}>
        {toggling ? '提交中…' : label}
      </button>
    )
  }

  function deleteButton(schedule: Schedule, style: 'secondary' | 'text-button') {
    return (
      <button type="button" className={`${style} danger-text`} disabled={!!pending} onClick={() => setDeleting(schedule)}>
        <Trash2 size={14} /> {style === 'secondary' ? '删除任务' : '删除'}
      </button>
    )
  }

  return (
    <>
      {current && (
        <button className="text-button fit" onClick={() => select('')}>
          <ArrowLeft size={16} />
          返回定时任务
        </button>
      )}
      <PageHeading
        title={current?.name || '定时任务'}
        description={current?.personal
          ? '个人定时任务的编辑和恢复在原飞书会话中进行。'
          : current?.admin_created ? '正式触发和试运行优先使用 Agent 的后台定时任务账号，并按投递配置发送结果。'
          : current ? '正式触发和试运行均按当前投递配置发送结果。'
          : '配置 Agent 按计划运行，并按需将结果发送到飞书。'}
        actions={current ? (
          <>
            {current.personal ? current.enabled && toggleButton(current, 'secondary') : (
              <>
                <button className="secondary" disabled={!!pending} onClick={() => setEditing(current)}>
                  <Pencil size={16} />
                  编辑任务
                </button>
                {trialButton(current, 'primary')}
              </>
            )}
            {deleteButton(current, 'secondary')}
          </>
        ) : (
          <>
            <button className="secondary icon-btn" disabled={!!pending} aria-label="刷新任务列表" onClick={list.reload}>
              <RefreshCw size={16} />
            </button>
            <button className="primary" disabled={!!pending || (!list.data && !list.error)} onClick={startNew}>
              <Plus size={17} />
              新建任务
            </button>
          </>
        )}
      />
      {notice && (!notice.id || notice.id === selected) && <Notice message={notice.message} success={notice.success} />}
      {list.error && <Notice message={list.error} />}
      {!list.data && !list.error && <Loading />}
      {current && (
        <section className="surface panel-content" aria-label="任务信息">
          <dl className="facts">
            <div><dt>创建人</dt><dd>{scheduleCreatorLabel(current, users.data ?? [])}</dd></div>
            <div><dt>状态</dt><dd><ScheduleStatus schedule={current} /></dd></div>
          </dl>
        </section>
      )}
      {current && <ScheduleHistory key={current.id} schedule={current} revision={historyRevision} onRun={onRun} />}
      {list.data && !current && (
        <section className="surface">
          {selected && <Notice message="当前项目中找不到此定时任务。" />}
          {list.data.length ? (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>任务</th>
                    <th>创建人</th>
                    <th>Agent</th>
                    <th>计划</th>
                    <th>下次触发</th>
                    <th>状态</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {list.data.map((schedule) => (
                    <tr key={schedule.id}>
                      <td>
                        <button className="text-button" onClick={() => select(schedule.id)}>{schedule.name}</button>
                        {schedule.personal && <small className="table-detail">个人任务</small>}
                      </td>
                      <td>{scheduleCreatorLabel(schedule, users.data ?? [])}</td>
                      <td>{agents.data?.find((agent) => agent.id === schedule.agent_id)?.name || schedule.agent_id}</td>
                      <td><code>{schedule.cron}</code><small className="table-detail">{schedule.timezone}</small></td>
                      <td>{schedule.enabled ? dateTime(schedule.next_fire_at, schedule.timezone) : '—'}</td>
                      <td><ScheduleStatus schedule={schedule} /></td>
                      <td>
                        <div className="row-actions">
                          {!schedule.personal && (
                            <>
                              <button className="text-button" disabled={!!pending} onClick={() => setEditing(schedule)}>
                                <Pencil size={14} /> 编辑
                              </button>
                              {trialButton(schedule, 'text-button')}
                            </>
                          )}
                          {(!schedule.personal || schedule.enabled) && toggleButton(schedule, 'text-button')}
                          {deleteButton(schedule, 'text-button')}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : <Empty title="暂无定时任务" description="新建任务，选择 Agent 并设置触发时间。" />}
        </section>
      )}
      {editing && (
        <ScheduleEditor
          initial={editing}
          agents={agents.data ?? []}
          agentsError={agents.error}
          users={users.data ?? []}
          onClose={() => setEditing(undefined)}
          onSave={(saved) => {
            store(saved)
            setEditing(undefined)
          }}
        />
      )}
      {deleting && (
        <ConfirmScheduleDeletion
          schedule={deleting}
          onClose={() => setDeleting(undefined)}
          onDeleted={() => {
            list.setData((previous) => previous?.filter((schedule) => schedule.id !== deleting.id))
            retryKeys.current.delete(deleting.id)
            setDeleting(undefined)
            if (deleting.id === selected) onSelect('')
            setNotice({ message: '已删除定时任务。', success: true })
          }}
        />
      )}
    </>
  )
}

function ConfirmScheduleDeletion({ schedule, onClose, onDeleted }: {
  schedule: Schedule
  onClose: () => void
  onDeleted: () => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function remove() {
    setBusy(true)
    setError('')
    try {
      await deleteSchedule(schedule.tenant_id, schedule.id, schedule.version)
      onDeleted()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Drawer
      title="删除定时任务"
      onClose={() => {
        if (!busy) onClose()
      }}
    >
      <div className="form-stack">
        <p>删除「{schedule.name}」后，任务将停止创建新的运行。</p>
        {error && <Notice message={error} />}
        <div className="form-footer">
          <button type="button" className="secondary" disabled={busy} onClick={onClose}>取消</button>
          <button type="button" className="danger" disabled={busy} onClick={() => void remove()}>
            {busy ? '删除中…' : '确认删除'}
          </button>
        </div>
      </div>
    </Drawer>
  )
}

function ScheduleStatus({ schedule }: { schedule: Schedule }) {
  const reason = !schedule.enabled && schedule.pause_reason
  return (
    <div>
      <Status value={schedule.enabled ? 'enabled' : 'disabled'} />
      {reason && <small className="table-detail">{pauseReasons[reason] || reason}</small>}
    </div>
  )
}

function ScheduleEditor({
  initial,
  agents,
  agentsError,
  users,
  onClose,
  onSave,
}: {
  initial: ScheduleInput
  agents: Resource[]
  agentsError: string
  users: ProjectUser[]
  onClose: () => void
  onSave: (saved: Schedule) => void
}) {
  const bots = useResourceData(() => resources(initial.tenant_id, 'feishu'), [initial.tenant_id])
  const [form, setForm] = useState(initial)
  const [manualRecipient, setManualRecipient] = useState(false)
  const [timing, setTiming] = useState(() => scheduleTiming(initial.cron))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [previewing, setPreviewing] = useState(false)
  const [preview, setPreview] = useState<{ cron: string; timezone: string; times?: string[]; error?: string }>()
  const change = (changes: Partial<ScheduleInput>) => setForm((previous) => ({ ...previous, ...changes }))
  const delivery = form.delivery
  const needsFeishuUsers = delivery?.recipient_type === 'open_id'
  const botAppID = bots.data?.find((bot) => bot.id === delivery?.binding_id)?.data.app_id
  const recipients = typeof botAppID === 'string' && botAppID ? feishuRecipients(users, botAppID) : []
  const cron = scheduleCron(timing.frequency, timing.time, timing.weekday, form.cron)
  const timezone = form.timezone.trim()
  const visiblePreview = preview?.cron === cron && preview.timezone === timezone ? preview : undefined

  function changeDelivery(changes: Partial<ScheduleDelivery>) {
    if (delivery) change({ delivery: { ...delivery, ...changes } })
  }

  async function showPreview() {
    setPreviewing(true)
    setPreview(undefined)
    try {
      const { times } = await previewSchedule(cron, timezone)
      setPreview({ cron, timezone, times })
    } catch (err) {
      setPreview({ cron, timezone, error: errorText(err) })
    } finally {
      setPreviewing(false)
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    setSaving(true)
    setError('')
    try {
      const saved = await saveSchedule({
        ...form,
        name: form.name.trim(),
        instructions: form.instructions.trim(),
        cron,
        timezone,
        delivery: delivery && { ...delivery, recipient_id: delivery.recipient_id.trim() },
      })
      onSave(saved)
    } catch (err) {
      setError(errorText(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Drawer title={initial.id ? '编辑定时任务' : '新建定时任务'} onClose={() => { if (!saving) onClose() }}>
      <form className="form-stack" onSubmit={submit}>
        <div className="fields">
          <Field label="任务名称">
            <input required value={form.name} onChange={(event) => change({ name: event.target.value })} />
          </Field>
          <Field label="执行 Agent">
            <ProjectSelect options={agents} value={form.agent_id} onChange={(agent_id) => change({ agent_id })} />
          </Field>
          <Field label="任务指令" wide>
            <textarea required rows={5} value={form.instructions} onChange={(event) => change({ instructions: event.target.value })} />
          </Field>
          <Field label="频率">
            <select value={timing.frequency} onChange={(event) => setTiming({ ...timing, frequency: event.target.value as ScheduleFrequency })}>
              <option value="daily">每天</option>
              <option value="weekly">每周</option>
              <option value="cron">自定义 Cron</option>
            </select>
          </Field>
          <Field label="时区">
            <input required value={form.timezone} placeholder="Asia/Shanghai" onChange={(event) => change({ timezone: event.target.value })} />
          </Field>
          {timing.frequency === 'cron' ? (
            <Field label="Cron 表达式" hint="依次填写分钟、小时、日期、月份、星期，共 5 个字段。" wide>
              <input required value={form.cron} placeholder="0 9 * * 1-5" onChange={(event) => change({ cron: event.target.value })} />
            </Field>
          ) : (
            <Field label="触发时间">
              <input required type="time" value={timing.time} onChange={(event) => setTiming({ ...timing, time: event.target.value })} />
            </Field>
          )}
          {timing.frequency === 'weekly' && (
            <Field label="每周哪一天">
              <select value={timing.weekday} onChange={(event) => setTiming({ ...timing, weekday: event.target.value })}>
                {weekdays.map((day, index) => <option key={day} value={index}>{day}</option>)}
              </select>
            </Field>
          )}
        </div>
        <div>
          <button type="button" className="secondary" disabled={!cron || !timezone || previewing} onClick={() => void showPreview()}>
            <CalendarClock size={16} />
            {previewing ? '正在计算…' : '预览未来 3 次触发'}
          </button>
          {visiblePreview?.error && <Notice message={visiblePreview.error} />}
          {visiblePreview?.times && (
            <ol aria-label={`下次触发时间（${timezone}）`} aria-live="polite">
              {visiblePreview.times.map((time) => <li key={time}>{dateTime(time, timezone)}</li>)}
            </ol>
          )}
        </div>
        <Toggle label="启用定时任务" checked={form.enabled} set={(enabled) => change({ enabled })} />
        <Toggle
          label="将结果发送到飞书"
          checked={!!delivery}
          set={(enabled) => {
            setManualRecipient(false)
            change({ delivery: enabled ? { binding_id: '', recipient_type: 'chat_id', recipient_id: '' } : undefined })
          }}
        />
        {delivery && (
          <div className="fields configuration">
            <Field label="飞书机器人">
              <ProjectSelect options={bots.data ?? []} value={delivery.binding_id} onChange={(binding_id) => {
                setManualRecipient(false)
                changeDelivery({ binding_id, recipient_id: needsFeishuUsers ? '' : delivery.recipient_id })
              }} />
            </Field>
            <Field label="接收方类型">
              <select value={delivery.recipient_type} onChange={(event) => {
                setManualRecipient(false)
                changeDelivery({ recipient_type: event.target.value as ScheduleDelivery['recipient_type'], recipient_id: '' })
              }}>
                <option value="chat_id">群聊</option>
                <option value="open_id">飞书用户</option>
              </select>
            </Field>
            {needsFeishuUsers && !manualRecipient ? (
              <Field label="收件人" hint="显示与所选机器人交互过的项目用户。" wide>
                <select required value={delivery.recipient_id} onChange={(event) => {
                  if (event.target.value === '_manual') {
                    setManualRecipient(true)
                    changeDelivery({ recipient_id: '' })
                  } else {
                    changeDelivery({ recipient_id: event.target.value })
                  }
                }}>
                  <option value="">选择飞书用户</option>
                  {delivery.recipient_id && !recipients.some((user) => user.openID === delivery.recipient_id) && (
                    <option value={delivery.recipient_id}>已配置的收件人</option>
                  )}
                  {recipients.map((user) => <option key={user.openID} value={user.openID}>{user.name}</option>)}
                  <option value="_manual">手动填写标识</option>
                </select>
              </Field>
            ) : (
              <Field label={manualRecipient ? '飞书用户标识' : '群聊 ID'} hint={manualRecipient ? '以 ou_ 开头。' : '以 oc_ 开头。'} wide>
                <input required value={delivery.recipient_id} onChange={(event) => changeDelivery({ recipient_id: event.target.value })} />
              </Field>
            )}
            {manualRecipient && <button type="button" className="text-button fit" onClick={() => setManualRecipient(false)}>从项目用户选择</button>}
            <Toggle label="运行失败时也发送通知" checked={!!delivery.notify_on_failure} set={(notify_on_failure) => changeDelivery({ notify_on_failure })} />
          </div>
        )}
        {agentsError && <Notice message={agentsError} />}
        {delivery && bots.error && <Notice message={bots.error} />}
        {error && <Notice message={error} />}
        <div className="form-footer">
          <button type="button" className="secondary" disabled={saving} onClick={onClose}>取消</button>
          <button type="submit" className="primary" disabled={saving || !cron || !timezone}>
            {saving ? '正在保存…' : '保存任务'}
          </button>
        </div>
      </form>
    </Drawer>
  )
}

function ProjectSelect({
  options,
  value,
  onChange,
  ...label
}: { options: Resource[]; value: string; onChange: (id: string) => void } & AriaAttributes) {
  return (
    <select {...label} required value={value} onChange={(event) => onChange(event.target.value)}>
      <option value="">请选择</option>
      {value && !options.some((item) => item.id === value) && <option value={value}>{value} · 不可用</option>}
      {options.map((item) => (
        <option key={item.id} value={item.id} disabled={!item.enabled && item.id !== value}>
          {item.name || item.id}{item.enabled ? '' : ' · 已停用'}
        </option>
      ))}
    </select>
  )
}

function ScheduleHistory({ schedule, revision, onRun }: { schedule: Schedule; revision: number; onRun: (id: string) => void }) {
  const { tenant_id, id, timezone } = schedule
  const history = useResourceData(() => listScheduleFirings(tenant_id, id), [tenant_id, id, revision])
  const [retrying, setRetrying] = useState('')
  const [error, setError] = useState('')

  async function retry(deliveryID: string) {
    setRetrying(deliveryID)
    setError('')
    try {
      await retryDelivery(tenant_id, deliveryID)
      history.reload()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setRetrying('')
    }
  }

  return (
    <section className="surface">
      <header className="section-header">
        <div>
          <h2>触发记录</h2>
          <p>{timezone}</p>
        </div>
        <button className="text-button" onClick={history.reload}><RefreshCw size={15} /> 刷新</button>
      </header>
      {(error || history.error) && <Notice message={error || history.error} />}
      {!history.data && !history.error && <Loading />}
      {history.data && (history.data.length ? (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>触发时间</th>
                <th>来源</th>
                <th>触发状态</th>
                <th>运行状态</th>
                <th>飞书投递</th>
              </tr>
            </thead>
            <tbody>
              {history.data.map((item) => {
                const runID = item.run_id
                const deliveryID = item.delivery_id
                return (
                  <tr key={item.id}>
                    <td>{dateTime(item.scheduled_at, timezone)}</td>
                    <td>{item.trigger === 'manual' ? '试运行' : '定时触发'}</td>
                    <td>
                      <Status value={item.status === 'queued' ? 'enqueued' : item.status} />
                      {item.reason && <small className="table-detail">{item.reason}</small>}
                    </td>
                    <td>
                      <div className="row-actions">
                        {item.run_status && <Status value={item.run_status} />}
                        {runID && <LinkButton onClick={() => onRun(runID)}>查看运行</LinkButton>}
                        {!item.run_status && !runID && '—'}
                      </div>
                    </td>
                    <td>
                      <div className="row-actions">
                        {item.delivery_state ? <Status value={item.delivery_state} /> : '—'}
                        {!schedule.personal && deliveryID && item.delivery_state === 'failed' && (
                          <button className="text-button" disabled={!!retrying} onClick={() => void retry(deliveryID)}>
                            {retrying === deliveryID ? '提交中…' : '重试投递'}
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      ) : <Empty title="暂无触发记录" />)}
    </section>
  )
}
