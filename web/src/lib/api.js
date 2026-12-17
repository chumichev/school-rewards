// Обёртка над fetch: JSON, CSRF-токен и единый формат ошибок.
let csrf = ''
let onUnauthorized = () => {}

export function setCSRF(t) { csrf = t || '' }
export function setUnauthorizedHandler(fn) { onUnauthorized = fn }

export class ApiError extends Error {
  constructor(status, code, message) {
    super(message || 'Ошибка запроса')
    this.status = status
    this.code = code
  }
}

export async function api(method, path, body, opts = {}) {
  const headers = {}
  let payload
  if (body instanceof FormData) payload = body
  else if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  if (method !== 'GET') headers['X-CSRF-Token'] = csrf
  let res
  try {
    res = await fetch(path, { method, headers, body: payload, credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, 'network', 'Нет связи с сервером')
  }
  if (res.status === 204) return null
  const text = await res.text()
  let data = null
  try { data = text ? JSON.parse(text) : null } catch { data = null }
  if (!res.ok) {
    if (res.status === 401 && !opts.allow401) onUnauthorized()
    const e = data?.error || {}
    throw new ApiError(res.status, e.code || 'http_' + res.status, e.message || 'Ошибка ' + res.status)
  }
  return data
}

export const get = (p) => api('GET', p)
export const post = (p, b) => api('POST', p, b ?? {})
export const put = (p, b) => api('PUT', p, b ?? {})
export const patch = (p, b) => api('PATCH', p, b ?? {})
export const del = (p, b) => api('DELETE', p, b)

export function qs(params) {
  const s = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== '') s.set(k, v)
  const q = s.toString()
  return q ? '?' + q : ''
}
