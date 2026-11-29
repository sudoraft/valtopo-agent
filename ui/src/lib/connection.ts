// Connection actions shared by the overview card and the Connection page. The connection to Valtopo is optional:
// connecting, pausing and disconnecting are all local decisions of the machine's administrator.
import { ref } from 'vue'
import { api, ApiError } from './api'
import { refreshSnapshot, snapshot } from './state'
import type { Status } from './types'

export const busy = ref(false)

/** Runs an action, refreshes the snapshot and returns an error key (UI catalog) or null. */
async function run(action: () => Promise<unknown>): Promise<{ key: string, detail?: string } | null> {
  busy.value = true
  try {
    await action()
    await refreshSnapshot()
    return null
  }
  catch (err) {
    if (err instanceof ApiError) return { key: err.key, detail: err.detail }
    return { key: 'network' }
  }
  finally {
    busy.value = false
  }
}

/** Enrolls with the two parts of an enrollment token; neither is stored by the agent. */
export function connectWith(tokenId: string, tokenSecret: string) {
  return run(() => api.post('/api/connection/connect', { tokenId: tokenId.trim(), tokenSecret: tokenSecret.trim() }))
}

/**
 * Text for a failed connection action. "connection.ipDenied" carries the IP address the server saw as its detail,
 * so it gets a message of its own; other errors show the server's localized text after the catalog text.
 */
export function failureText(t: (key: string, values?: Record<string, unknown>) => string, failure: { key: string, detail?: string }) {
  if (failure.key === 'connection.ipDenied') {
    return failure.detail ? t('errors.connection.ipDenied', { ip: failure.detail }) : t('errors.connection.ipDeniedUnknown')
  }
  return [t(`errors.${failure.key}`), failure.detail].filter(Boolean).join(' — ')
}

export function setPaused(paused: boolean) {
  return run(() => api.post<Status>('/api/connection/pause', { paused }))
}

/** Starts the disconnect; the agent may wait for the server's 30-second slot, so the snapshot is polled meanwhile. */
export async function disconnect() {
  const failure = await run(() => api.post('/api/connection/disconnect'))
  if (!failure) {
    for (let attempt = 0; attempt < 30; attempt++) {
      await new Promise(resolve => setTimeout(resolve, 2500))
      await refreshSnapshot()
      if (!snapshot.value?.status.disconnecting) break
    }
  }
  return failure
}
