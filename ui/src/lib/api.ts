// Small fetch wrapper for the local API. Every request carries the session's token in the X-CSRF-Token header and
// every state-changing one a JSON body (the server rejects anything else); every request also sends the interface
// language in X-Lang so server-side texts (collector reasons, delivery errors) come back translated.
//
// Once signed in, the server accepts the session cookie only together with its token. Cookies are not scoped by
// port, so a program of another local user on 127.0.0.1:<other port> would receive the cookie from this browser; the
// token is kept in localStorage, which belongs to this origin (scheme, host and port) alone. localStorage rather
// than sessionStorage keeps other tabs of the UI signed in.
import type { Session } from './types'

const storageKey = 'valtopo-agent-session'

/** Token of the anonymous session, used only to send the sign-in request; it is never stored. */
let anonymousToken = ''

function storedToken(): string {
  try {
    return localStorage.getItem(storageKey) ?? ''
  }
  catch {
    return ''
  }
}

function storeToken(token: string) {
  try {
    if (token) localStorage.setItem(storageKey, token)
    else localStorage.removeItem(storageKey)
  }
  catch {
    // Storage disabled: the token then lives in memory only (anonymousToken), and the tab stays signed in until reload.
    anonymousToken = token
  }
}

/** Token sent with the next request; read on every request, so a sign-in in another tab is picked up. */
function currentToken(): string {
  return storedToken() || anonymousToken
}
/** Current interface language, set by the i18n module. */
let language = 'en'

/** Called when the server says the session is gone (401); the app then shows the sign-in page. */
let onUnauthorized: () => void = () => {}

export class ApiError extends Error {
  constructor(
    public status: number,
    /** Key in the UI catalog (errors.*), e.g. "login.failed". */
    public key: string,
    /** Server text already localized, when the server provides one. */
    public detail?: string,
    public retryAfter?: number,
  ) {
    super(key)
  }
}

/** Catalog key that explains a failed request: the server's errors.* key, or the network error. */
export function errorKey(err: unknown): string {
  return err instanceof ApiError ? `errors.${err.key}` : 'errors.network'
}

export function setLanguage(code: string) {
  language = code
}

export function setUnauthorizedHandler(handler: () => void) {
  onUnauthorized = handler
}

/** Keeps the token returned by a successful sign-in. */
export function setCsrf(token: string) {
  storeToken(token)
}

/** Forgets the signed-in session's token (sign-out). */
export function forgetSession() {
  storeToken('')
  anonymousToken = ''
}

/**
 * Requests the UI sends by itself (periodic refreshes) are marked, so the agent does not count them as activity and
 * the session still ends after ui.session_idle when nobody uses the open tab.
 */
async function request<T>(method: string, path: string, body?: unknown, background = false): Promise<T> {
  const headers: Record<string, string> = { 'Accept': 'application/json', 'X-Lang': language }
  if (background) headers['X-Valtopo-Background'] = '1'
  const token = currentToken()
  if (token) headers['X-CSRF-Token'] = token
  if (method !== 'GET') headers['Content-Type'] = 'application/json'
  const response = await fetch(path, {
    method,
    headers,
    body: method === 'GET' ? undefined : JSON.stringify(body ?? {}),
    credentials: 'same-origin',
    cache: 'no-store',
  })
  // Anything that is not a JSON object (an empty body, a proxy's HTML error page) counts as an empty answer.
  const parsed: unknown = await response.json().catch(() => null)
  const data = (parsed !== null && typeof parsed === 'object' ? parsed : {}) as Record<string, unknown>
  if (!response.ok) {
    if (response.status === 401 && data.error === 'session') {
      // The token is dropped only if it is still the one sent: another tab may have signed in again meanwhile.
      if (token && storedToken() === token) storeToken('')
      onUnauthorized()
    }
    throw new ApiError(
      response.status,
      typeof data.error === 'string' ? data.error : 'internal',
      typeof data.message === 'string' ? data.message : undefined,
      typeof data.retryAfter === 'number' ? data.retryAfter : undefined,
    )
  }
  return data as T
}

export const api = {
  get: <T>(path: string) => request<T>('GET', path),
  /** A GET the UI sends on its own (a periodic refresh); it does not keep the session alive. */
  poll: <T>(path: string) => request<T>('GET', path, undefined, true),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, body),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body),

  /**
   * Reads the session. A signed-in session's token is kept; otherwise any stored token is stale and the anonymous
   * token is held in memory for the sign-in request.
   */
  async session(): Promise<Session> {
    const session = await request<Session>('GET', '/api/session')
    if (session.authenticated) {
      storeToken(session.csrf)
    }
    else {
      storeToken('')
      anonymousToken = session.csrf
    }
    return session
  },
}
