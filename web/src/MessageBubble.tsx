import type { ReactNode } from 'react'
import { Bot, Download, User } from 'lucide-react'
import { dateTime, downloadPath } from './api'
import type { Message } from './api'

export function MessageBubble({
  message,
  tenant,
  conversation,
  pending = false,
  userLabel = '你',
  action,
}: {
  message: Message
  tenant: string
  conversation: string
  pending?: boolean
  userLabel?: string
  action?: ReactNode
}) {
  if (message.role === 'tool')
    return (
      <details className="tool-message">
        <summary>工具结果 · {message.tool_id || '调用详情'}</summary>
        <pre className="payload">{message.text}</pre>
      </details>
    )
  const user = message.role === 'user'
  return (
    <article className={`message ${user ? 'user' : 'assistant'}`}>
      <span className={`message-icon ${user ? 'blue' : 'violet'}`}>
        {user ? <User size={16} /> : <Bot size={17} />}
      </span>
      <div className="message-content">
        <header>
          <strong>{user ? userLabel : 'Agent'}</strong>
          {pending ? <small>生成中…</small> : <small>{dateTime(message.created_at)}</small>}
          {action}
        </header>
        {message.text && <div className="message-text">{message.text}</div>}
        {message.attachments?.map((item) => (
          <a className="tag" key={item.file_id} href={downloadPath(item.file_id, tenant, conversation)}>
            <Download size={14} />
            附件
          </a>
        ))}
        {message.tools?.map((item) => (
          <details className="tool-message" key={item.id}>
            <summary>{item.name}</summary>
            <pre className="payload">{JSON.stringify(item.arguments, null, 2)}</pre>
          </details>
        ))}
      </div>
    </article>
  )
}
