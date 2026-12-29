export type Workspace = { id: string; owner: string; role: 'reader' | 'editor' | 'owner' }
export type Project = { id: string; name: string; revision: number }

export class ApiError extends Error {
  constructor(readonly status: number, readonly step?: string, readonly code?: string) {
    super(`Request failed with status ${status}`)
  }
}

export async function request<T>(path: string, token?: string, method = 'GET',
  data?: object, revision?: number, key?: string): Promise<T> {
  const headers = new Headers()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (key) headers.set('Idempotency-Key', key)
  if (data) headers.set('Content-Type', 'application/json')
  if (revision) headers.set('If-Match', `"${revision}"`)
  const response = await fetch('/api/v1' + path, {
    method, headers, body: JSON.stringify(data), credentials: 'omit',
    redirect: 'error', signal: AbortSignal.timeout(10000),
  })
  if (!response.ok) {
    const body = await response.json().catch(() => undefined)
    throw new ApiError(response.status, response.headers.get('X-Step') ?? undefined, body?.code)
  }
  return response.status === 204 ? undefined as T : response.json()
}

export function message(error: unknown) {
  if (error instanceof ApiError) {
    switch (error.status) {
      case 429: return 'Two CSV operations are already running. Try again shortly.'
      case 500: return 'The stored version failed verification. Contact the operator before continuing.'
      case 401: return 'The sign-in key was rejected. Check the key and try again.'
      case 403: return 'You have read-only access. Refresh workspaces to update your permissions.'
      case 404: return 'This project or workspace is no longer available. Refresh workspaces.'
      case 409: return 'A project already has this name. Choose another.'
      case 422: return 'Enter a name of 1 to 100 characters without control characters.'
    }
  }
  return 'Could not complete the request. Check your connection and try again.'
}
