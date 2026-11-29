// Shared application state: the session and the periodically refreshed snapshot. A tiny reactive module is enough
// here; the UI has a single user and a handful of pages.
import { useDocumentVisibility, useIntervalFn, useStorage } from '@vueuse/core'
import { computed, reactive, ref, watch } from 'vue'
import { api, setUnauthorizedHandler } from './api'
import { buildLayers, hostHealth } from './model'
import type { Session, Snapshot } from './types'

export const session = reactive<Session>({ authenticated: false, csrf: '', user: '', version: '', hostname: '', lockedSeconds: 0 })

export async function loadSession() {
  Object.assign(session, await api.session())
}

setUnauthorizedHandler(() => {
  session.authenticated = false
  snapshot.value = null
})

// ── Snapshot ────────────────────────────────────────────────────────────────

export const snapshot = ref<Snapshot | null>(null)
export const snapshotError = ref(false)
export const lastRefresh = ref(0)
let pending = 0
let latestRequest = 0

/** Reloads the snapshot; background marks the periodic refresh, which does not keep the session alive. */
export async function refreshSnapshot(background = false) {
  if (!session.authenticated) return
  // A periodic refresh is skipped while another request is still open, so a slow agent does not pile them up.
  if (background && pending > 0) return
  const sequence = ++latestRequest
  pending++
  try {
    const result = await (background ? api.poll<Snapshot>('/api/snapshot') : api.get<Snapshot>('/api/snapshot'))
    // An answer that arrives after a newer request was sent, or after signing out, is dropped.
    if (sequence !== latestRequest || !session.authenticated) return
    snapshot.value = result
    snapshotError.value = false
    lastRefresh.value = Date.now()
  }
  catch {
    if (sequence === latestRequest && session.authenticated) snapshotError.value = true
  }
  finally {
    pending--
  }
}

/** Layers and health derived from the snapshot, shared by the overview, topology and inventory pages. */
export const layers = computed(() => (snapshot.value ? buildLayers(snapshot.value) : []))
export const machineHealth = computed(() => (snapshot.value ? hostHealth(snapshot.value, layers.value) : 'unknown'))

// Automatic refresh while the tab is visible. The interval is chosen per browser (the agent samples every 30 s, so
// faster than 5 s shows nothing new); 0 turns it off and the page refreshes only on demand.
export const REFRESH_OPTIONS = [0, 5, 15, 30, 60] as const
export const refreshSeconds = useStorage<number>('valtopo-agent-refresh', 15)
const visibility = useDocumentVisibility()
const interval = computed(() => Math.max(refreshSeconds.value, 1) * 1000)
const { pause, resume } = useIntervalFn(() => refreshSnapshot(true), interval, { immediate: false })
watch([() => session.authenticated, visibility, refreshSeconds], ([authenticated, visible, seconds], previous) => {
  const becameActive = authenticated && visible === 'visible' && (!previous || !previous[0] || previous[1] !== 'visible')
  if (becameActive) refreshSnapshot()
  if (authenticated && visible === 'visible' && seconds > 0) resume()
  else pause()
}, { immediate: true })
