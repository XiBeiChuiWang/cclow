import { useEffect, useState } from 'react'
import { Square } from 'lucide-react'
import { api, errorText, params, requestRunStop, runPath } from './api'
import type { Run } from './api'
import { terminalStatuses } from './console'

export function RunStopButton({
  run,
  tenant,
  onChanged,
  onError,
  className = 'text-button danger-text',
}: {
  run: Pick<Run, 'run_id' | 'status' | 'cancel_requested'>
  tenant: string
  onChanged: (run: Run) => void
  onError: (message: string) => void
  className?: string
}) {
  const [requesting, setRequesting] = useState(false)
  const { run_id: id, status, cancel_requested: cancelRequested } = run
  const terminal = terminalStatuses.includes(status)
  const stopping = !terminal && cancelRequested && status !== 'needs_attention'

  useEffect(() => {
    if (!stopping) return
    let mounted = true
    let retryDelay = 1000
    let timer: ReturnType<typeof setTimeout>
    async function refresh() {
      try {
        const updated = await api<Run>(runPath(id) + params({ tenant_id: tenant }))
        if (!mounted) return
        if (retryDelay > 1000) {
          retryDelay = 1000
          onError('')
        }
        if (updated.status !== status || !updated.cancel_requested) {
          onChanged(updated)
        } else {
          timer = setTimeout(() => void refresh(), 500)
        }
      } catch (err) {
        if (!mounted) return
        onError(errorText(err))
        timer = setTimeout(() => void refresh(), retryDelay)
        retryDelay = Math.min(retryDelay * 2, 8000)
      }
    }
    timer = setTimeout(() => void refresh(), 300)
    return () => {
      mounted = false
      clearTimeout(timer)
    }
  }, [id, onChanged, onError, status, stopping, tenant])

  async function stop() {
    if (status === 'needs_attention' &&
      !window.confirm('停止任务并放行后续任务？已发出的工具调用结果仍待核对。')) return
    setRequesting(true)
    onError('')
    try {
      onChanged(await requestRunStop(tenant, id))
    } catch (err) {
      onError(errorText(err))
    } finally {
      setRequesting(false)
    }
  }

  if (terminal) return null
  return (
    <button type="button" className={className} disabled={requesting || stopping} onClick={() => void stop()}>
      <Square size={14} />
      {requesting || stopping ? '正在停止…' : '停止任务'}
    </button>
  )
}
