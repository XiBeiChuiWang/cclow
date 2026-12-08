import type { ProjectUser, ScheduleCreator, UserAuthorization } from './api'

export function projectUserLabel(user: ProjectUser): string {
  const { identities } = user
  const feishu = identities.find((identity) => identity.source === 'feishu')
  if (user.display_name && user.display_name !== feishu?.subject) return user.display_name
  if (feishu) return `飞书用户 · ${user.id.slice(-6)}`
  return identities.find((identity) => identity.source === 'api')?.subject || user.id
}

export function feishuRecipients(users: ProjectUser[], appID: string): { openID: string; name: string }[] {
  return users.flatMap((user) => {
    const identity = user.identities.find((item) => item.source === 'feishu' && item.issuer === appID)
    return identity ? [{ openID: identity.subject, name: projectUserLabel(user) }] : []
  })
}

export function cliAuthorizationLabel({ provider, metadata }: UserAuthorization, user: ProjectUser): string {
  if (provider === 'platform:lark-cli') {
    const name = metadata?.display_name
    return name && name !== metadata.provider_account_id ? name : projectUserLabel(user)
  }
  return metadata?.display_name || metadata?.login || metadata?.provider_account_id || (provider === 'platform:gh' ? 'GitHub CLI' : provider)
}

export function scheduleCreatorLabel(schedule: ScheduleCreator, users: ProjectUser[]): string {
  if (schedule.admin_created) return schedule.created_by
  const user = users.find((item) => item.id === schedule.creator_user_id)
  return user ? projectUserLabel(user) : `飞书用户 · ${schedule.creator_user_id.slice(-6)}`
}
