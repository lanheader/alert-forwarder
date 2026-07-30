export class ApiError extends Error {
  constructor(message, status = 500, payload = null) {
    super(message || '请求失败')
    this.name = 'ApiError'
    this.status = status
    this.payload = payload
  }
}

export function readCookie(name) {
  const prefix = `${name}=`
  return document.cookie
    .split(';')
    .map((item) => item.trim())
    .find((item) => item.startsWith(prefix))
    ?.slice(prefix.length) || ''
}

export function buildQuery(params = {}) {
  const query = new URLSearchParams()
  Object.entries(params).forEach(([key, value]) => {
    if (value === undefined || value === null || value === '') {
      return
    }
    if (Array.isArray(value)) {
      value.forEach((item) => {
        if (item !== undefined && item !== null && item !== '') {
          query.append(key, item)
        }
      })
      return
    }
    query.set(key, value)
  })
  const encoded = query.toString()
  return encoded ? `?${encoded}` : ''
}

async function parseResponse(response) {
  const contentType = response.headers.get('content-type') || ''
  if (contentType.includes('application/json')) {
    return response.json()
  }
  return response.text()
}

async function request(url, options = {}) {
  const {
    method = 'GET',
    params,
    body,
    headers = {}
  } = options

  const finalURL = `${url}${buildQuery(params)}`
  const finalHeaders = {
    Accept: 'application/json',
    ...headers
  }

  const init = {
    method,
    credentials: 'same-origin',
    headers: finalHeaders
  }

  if (body !== undefined) {
    init.body = JSON.stringify(body)
    init.headers['Content-Type'] = 'application/json'
  }

  if (method !== 'GET' && method !== 'HEAD') {
    const csrfToken = readCookie('alert_forwarder_csrf')
    if (csrfToken) {
      init.headers['X-CSRF-Token'] = csrfToken
    }
  }

  const response = await fetch(finalURL, init)
  if (response.status === 401 && window.location.pathname !== '/ui/login') {
    window.location.href = '/ui/login'
    throw new ApiError('未登录或登录已失效', 401)
  }

  const payload = await parseResponse(response)
  if (!response.ok) {
    const message = typeof payload === 'object' && payload?.error ? payload.error : `请求失败（${response.status}）`
    throw new ApiError(message, response.status, payload)
  }

  return payload
}

export function apiGet(url, params) {
  return request(url, { method: 'GET', params })
}

export function apiPost(url, body) {
  return request(url, { method: 'POST', body })
}

export function buildExportURL(path, params) {
  return `${path}${buildQuery(params)}`
}
