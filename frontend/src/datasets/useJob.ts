import { useEffect, useRef, useState } from 'react'
import { ApiError, message, request } from '../api'

type Action = 'GET' | 'POST' | 'DELETE'
export const outcomes: Record<string, string> = {
  expired: 'Worker lost its lease', transient: 'Temporary service interruption',
  integrity: 'Source verification failed', resource_limit: 'Analysis exceeded the worker budget',
  missing_key: 'A key is null or empty', duplicate_key: 'A key occurs more than once',
  cardinality_limit: 'The operation would exceed the output row or cell limit',
  timeout: 'Analysis timed out', access_revoked: 'Editor access was removed',
}

export function useJob<T extends { id: string; state: string }>(url: string, token: string, expired: (e: unknown) => void, initialId = '') {
  const [job, setJob] = useState<T>()
  const [action, setAction] = useState<Action>('GET')
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState('')
  const payload = useRef<object | undefined>(undefined)
  const key = useRef('')
  const generation = useRef(0)
  const timer = useRef<number | undefined>(undefined)
  const active = job?.state === 'running' || job?.state === 'queued'

  async function load(method: Action, id = '', data?: object) {
    window.clearTimeout(timer.current)
    const ticket = ++generation.current
    setAction(method)
    setError('')
    if (!id || method !== 'GET') setBusy(true)
    if (method === 'POST' && (!key.current || data !== payload.current)) {
      key.current = crypto.randomUUID()
      payload.current = data
    }
    try {
      const next = await request<T | undefined>(id ? url + '/' + id : url, token, method,
        data, undefined, method === 'POST' ? key.current : undefined)
      if (ticket !== generation.current) return
      key.current = ''
      setJob(next)
      if (next?.state === 'queued' || next?.state === 'running') {
        timer.current = window.setTimeout(() => load('GET', next.id), 800)
      }
    } catch (e) {
      if (ticket !== generation.current) return
      if (e instanceof ApiError && e.status === 401) return expired(e)
      if (e instanceof ApiError && [403, 404].includes(e.status)) setJob(undefined)
      setError(e instanceof ApiError && e.status === 429 ? 'Worker queue is full. Try again shortly.'
        : e instanceof ApiError && e.status === 409 ? 'This request key belongs to a different version.'
        : e instanceof ApiError && e.status === 422 ? 'Check the plan and try again.' : message(e))
    } finally {
      if (ticket === generation.current) setBusy(false)
    }
  }

  useEffect(() => {
    load('GET', initialId)
    return () => { generation.current++; window.clearTimeout(timer.current) }
  }, [url, token, initialId])

  function retry() {
    load(action, action === 'POST' ? '' : job?.id ?? initialId, action === 'POST' ? payload.current : undefined)
  }
  return { job, busy, error, action, active, load, retry }
}
