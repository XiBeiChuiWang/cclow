import { useState } from 'react'
import { ArrowLeft, RefreshCw } from 'lucide-react'
import { dateTime, errorText, listProjectUsers, listUserAuthorizations, revokeUserAuthorization, setProjectUserEnabled } from './api'
import type { ProjectIdentity, ProjectUser, UserAuthorization } from './api'
import { Drawer, Empty, Loading, Notice, PageHeading, Status, useResourceData } from './ui'
import { cliAuthorizationLabel, projectUserLabel } from './userLabels'

const sourceNames: Record<ProjectIdentity['source'], string> = { feishu: '飞书', api: 'API' }
const providerNames: Record<string, string> = { 'platform:gh': 'GitHub CLI', 'platform:lark-cli': '飞书 CLI' }

export function Users({ tenant, selected, onSelect }: {
  tenant: string
  selected: string
  onSelect: (id: string) => void
}) {
  const users = useResourceData(() => listProjectUsers(tenant), [tenant])
  const current = users.data?.find((user) => user.id === selected)
  if (current) {
    return (
      <UserDetail
        key={current.id}
        user={current}
        onBack={() => onSelect('')}
        onChange={(saved) => users.setData((previous) => previous?.map((user) => user.id === saved.id
          ? { ...user, enabled: saved.enabled }
          : user))}
      />
    )
  }

  return (
    <>
      <PageHeading
        title="项目用户"
        description="查看用户身份与个人 CLI 授权，管理项目访问。"
        actions={<button type="button" className="secondary" onClick={users.reload}><RefreshCw size={16} /> 刷新</button>}
      />
      {users.error && <Notice message={users.error} />}
      {!users.data && !users.error && <Loading />}
      {users.data && (
        <>
          {selected && <Notice message="当前项目中找不到此用户。" />}
          <section className="surface">
            {users.data.length ? (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr><th>用户</th><th>身份来源</th><th>状态</th><th>最近活动</th></tr>
                  </thead>
                  <tbody>
                    {users.data.map((user) => (
                      <tr key={user.id}>
                        <td>
                          <button type="button" className="text-button" onClick={() => onSelect(user.id)}>
                            {projectUserLabel(user)}
                          </button>
                        </td>
                        <td>{[...new Set(user.identities.map((identity) => sourceNames[identity.source]))].join('、') || '—'}</td>
                        <td><Status value={user.enabled ? 'enabled' : 'disabled'} /></td>
                        <td>{dateTime(user.last_seen_at)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : <Empty title="暂无项目用户" />}
          </section>
        </>
      )}
    </>
  )
}

function UserDetail({ user, onBack, onChange }: {
  user: ProjectUser
  onBack: () => void
  onChange: (user: ProjectUser) => void
}) {
  const authorizations = useResourceData(() => listUserAuthorizations(user.tenant_id, user.id), [user.tenant_id, user.id, user.enabled])
  const [updating, setUpdating] = useState(false)
  const [confirmingDisable, setConfirmingDisable] = useState(false)
  const [notice, setNotice] = useState<{ message: string; success: boolean }>()
  const [revoking, setRevoking] = useState<UserAuthorization>()

  function closeDisable() {
    if (updating) return
    setConfirmingDisable(false)
    setNotice(undefined)
  }

  async function toggleEnabled() {
    setUpdating(true)
    setNotice(undefined)
    try {
      const saved = await setProjectUserEnabled(user.tenant_id, user.id, !user.enabled)
      onChange(saved)
      setConfirmingDisable(false)
      setNotice({ message: saved.enabled ? '用户已启用。' : '用户已停用。', success: true })
    } catch (err) {
      setNotice({ message: errorText(err), success: false })
    } finally {
      setUpdating(false)
    }
  }

  return (
    <>
      <button type="button" className="text-button fit" onClick={onBack}><ArrowLeft size={16} /> 返回项目用户</button>
      <PageHeading
        title={projectUserLabel(user)}
        actions={
          <button
            type="button"
            className="secondary"
            disabled={updating}
            onClick={() => {
              if (user.enabled) {
                setNotice(undefined)
                setConfirmingDisable(true)
              } else {
                void toggleEnabled()
              }
            }}
          >
            {updating ? '提交中…' : user.enabled ? '停用用户' : '启用用户'}
          </button>
        }
      />
      {notice && !confirmingDisable && <Notice message={notice.message} success={notice.success} />}
      <section className="panel">
        <header><h2>用户信息</h2></header>
        <div className="panel-content">
          <dl className="facts">
            <div><dt>项目用户 ID</dt><dd><code>{user.id}</code></dd></div>
            <div><dt>状态</dt><dd><Status value={user.enabled ? 'enabled' : 'disabled'} /></dd></div>
            <div><dt>创建时间</dt><dd>{dateTime(user.created_at)}</dd></div>
            <div><dt>最近活动</dt><dd>{dateTime(user.last_seen_at)}</dd></div>
          </dl>
        </div>
      </section>
      <section className="surface">
        <header className="section-header"><h2>关联身份</h2></header>
        {user.identities.length ? (
          <div className="table-wrap">
            <table>
              <thead><tr><th>来源</th><th>签发方</th><th>身份标识</th><th>应用</th></tr></thead>
              <tbody>
                {user.identities.map(({ source, issuer, subject, application }) => (
                  <tr key={JSON.stringify([source, issuer, subject, application])}>
                    <td>{sourceNames[source]}</td><td><code>{issuer || '—'}</code></td>
                    <td>{source === 'feishu' ? projectUserLabel(user) : <code>{subject}</code>}</td><td><code>{application || '—'}</code></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : <Empty title="暂无关联身份" />}
      </section>
      <section className="surface">
        <header className="section-header">
          <h2>个人 CLI 授权</h2>
          <button type="button" className="text-button" disabled={!!revoking} onClick={authorizations.reload}>
            <RefreshCw size={15} /> 刷新
          </button>
        </header>
        {authorizations.error && <Notice message={authorizations.error} />}
        {!authorizations.data && !authorizations.error && <Loading />}
        {authorizations.data && (authorizations.data.length ? (
          <div className="table-wrap">
            <table className="authorization-table">
              <thead><tr><th>账号</th><th>状态</th><th>权限范围</th><th>授权与有效期</th><th>操作</th></tr></thead>
              <tbody>
                {authorizations.data.map((authorization) => (
                  <AuthorizationRow key={authorization.id} user={user} authorization={authorization} onRevoke={() => setRevoking(authorization)} />
                ))}
              </tbody>
            </table>
          </div>
        ) : <Empty title="暂无个人 CLI 授权" />)}
      </section>
      {confirmingDisable && (
        <Drawer title="停用项目用户" onClose={closeDisable}>
          <div className="form-stack">
            <p>停用后，「{projectUserLabel(user)}」将无法访问项目，个人定时任务会暂停。</p>
            {notice && <Notice message={notice.message} />}
            <div className="form-footer">
              <button type="button" className="secondary" disabled={updating} onClick={closeDisable}>取消</button>
              <button type="button" className="danger" disabled={updating} onClick={() => void toggleEnabled()}>
                {updating ? '提交中…' : '确认停用'}
              </button>
            </div>
          </div>
        </Drawer>
      )}
      {revoking && (
        <RevokeAuthorization
          user={user}
          authorization={revoking}
          onClose={() => setRevoking(undefined)}
          onRevoked={() => {
            setRevoking(undefined)
            setNotice({ message: '已在 cclow 撤销此授权。', success: true })
            authorizations.reload()
          }}
        />
      )}
    </>
  )
}

function AuthorizationRow({ authorization, user, onRevoke }: { authorization: UserAuthorization; user: ProjectUser; onRevoke: () => void }) {
  const { status, provider, metadata, authorized_at } = authorization
  const name = cliAuthorizationLabel(authorization, user)
  const providerName = providerNames[provider] || provider
  const showAccountID = provider !== 'platform:lark-cli'
  return (
    <tr>
      <td>
        <strong>{name}</strong>
        {name !== providerName && <small className="table-detail">{providerName}</small>}
        {showAccountID && metadata?.login && metadata.login !== name && <small className="table-detail"><code>{metadata.login}</code></small>}
        {showAccountID && metadata?.provider_account_id && <small className="table-detail">账号 ID <code>{metadata.provider_account_id}</code></small>}
        {metadata?.issuer && <small className="table-detail">签发方 <code>{metadata.issuer}</code></small>}
      </td>
      <td><Status value={status} /></td>
      <td><code>{metadata?.scopes?.join('、') || '—'}</code></td>
      <td>
        <span>授权 {dateTime(authorized_at)}</span>
        <small className="table-detail">凭证到期 {dateTime(metadata?.expires_at)}</small>
        <small className="table-detail">刷新凭证到期 {dateTime(metadata?.refresh_expires_at)}</small>
      </td>
      <td>
        {status === 'revoked' ? '—' : (
          <button type="button" className="text-button danger-text" onClick={onRevoke}>本地撤销</button>
        )}
      </td>
    </tr>
  )
}

function RevokeAuthorization({ user, authorization, onClose, onRevoked }: {
  user: ProjectUser
  authorization: UserAuthorization
  onClose: () => void
  onRevoked: () => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function revoke() {
    setBusy(true)
    setError('')
    try {
      await revokeUserAuthorization(user.tenant_id, user.id, authorization.id)
      onRevoked()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Drawer title="本地撤销 CLI 授权" onClose={() => { if (!busy) onClose() }}>
      <div className="form-stack">
        <p>撤销后，用户需要重新授权才能在 cclow 中使用「{cliAuthorizationLabel(authorization, user)}」。</p>
        {error && <Notice message={error} />}
        <div className="form-footer">
          <button type="button" className="secondary" disabled={busy} onClick={onClose}>取消</button>
          <button type="button" className="danger" disabled={busy} onClick={() => void revoke()}>
            {busy ? '撤销中…' : '确认撤销'}
          </button>
        </div>
      </div>
    </Drawer>
  )
}
