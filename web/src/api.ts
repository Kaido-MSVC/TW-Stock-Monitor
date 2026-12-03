const storageKey = 'twstockmonitor.session'

function readSessionToken() {
  const fragment = /^#session=([0-9a-f]{64})$/.exec(window.location.hash)
  if (fragment) window.history.replaceState(null, '', window.location.pathname + window.location.search)
  try {
    if (fragment) sessionStorage.setItem(storageKey, fragment[1])
    return fragment ? fragment[1] : (sessionStorage.getItem(storageKey) ?? '')
  } catch {
    return fragment?.[1] ?? ''
  }
}

const token = readSessionToken()

export function connect() {
  return request<{ version: string }>('/session')
}

export async function request<T>(path: string, signal?: AbortSignal): Promise<T> {
  return (await apiFetch(path, { signal })).json() as Promise<T>
}

export async function mutate<T>(path: string, method: 'POST' | 'PUT', body: object = {}, signal?: AbortSignal): Promise<T> {
  const response = await apiFetch(path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal,
  })
  return response.json() as Promise<T>
}

export async function downloadCSV(code?: string) {
  const kind = code ? 'stock' : 'watchlist'
  const response = await apiFetch('/export/' + kind + (code ? '?code=' + encodeURIComponent(code) : ''))
  const url = URL.createObjectURL(await response.blob())
  const link = document.createElement('a')
  link.href = url
  link.download = kind + '.csv'
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

async function apiFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers)
  if (token) headers.set('Authorization', 'Bearer ' + token)
  const response = await fetch('/api' + path, { ...init, headers, redirect: 'error' })
  if (!response.ok) throw new Error((await response.text()).trim())
  return response
}
