<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import CodeBlock from '@/components/CodeBlock.vue'
import PageHeader from '@/components/PageHeader.vue'
import UiBadge from '@/components/ui/Badge.vue'
import UiButton from '@/components/ui/Button.vue'
import UiInput from '@/components/ui/Input.vue'
import UiPanel from '@/components/ui/Panel.vue'
import { api, ApiError, errorKey } from '@/lib/api'
import { snapshot } from '@/lib/state'
import type { Access } from '@/lib/types'
import IconKeyRound from '~icons/lucide/key-round'
import IconRefreshCw from '~icons/lucide/refresh-cw'

// Maintenance: change the administrator password, check for releases and see how the UI is exposed on the network.
// Connecting to and disconnecting from Valtopo live on the Connection page. Network access comes from config.yaml and
// is shown read-only: only the machine's administrators may change who can reach this UI.
const { t } = useI18n()

type Feedback = { tone: 'ok' | 'bad', text: string } | null

function failure(err: unknown): Feedback {
  return { tone: 'bad', text: [t(errorKey(err)), err instanceof ApiError ? err.detail : ''].filter(Boolean).join(' — ') }
}

// ── Password ────────────────────────────────────────────────────────────────
const password = reactive({ current: '', next: '', confirm: '' })
const passwordFeedback = ref<Feedback>(null)
const passwordBusy = ref(false)
async function changePassword() {
  if (password.next !== password.confirm) {
    passwordFeedback.value = { tone: 'bad', text: t('errors.maintenance.passwordMismatch') }
    return
  }
  passwordBusy.value = true
  try {
    await api.post('/api/password', { current: password.current, new: password.next })
    passwordFeedback.value = { tone: 'ok', text: t('maintenance.passwordChanged') }
    Object.assign(password, { current: '', next: '', confirm: '' })
  }
  catch (err) {
    passwordFeedback.value = failure(err)
  }
  finally {
    passwordBusy.value = false
  }
}

// ── Updates ─────────────────────────────────────────────────────────────────
const latest = ref('')
const updateFeedback = ref<Feedback>(null)
const updateBusy = ref(false)
async function checkUpdate() {
  updateBusy.value = true
  try {
    latest.value = (await api.post<{ latest: string }>('/api/update-check')).latest
    updateFeedback.value = null
  }
  catch (err) {
    updateFeedback.value = failure(err)
  }
  finally {
    updateBusy.value = false
  }
}

// ── Network access ──────────────────────────────────────────────────────────
const access = ref<Access | null>(null)
onMounted(async () => {
  try {
    access.value = await api.get<Access>('/api/access')
  }
  catch {
    access.value = null
  }
})

const accessUrl = computed(() => {
  if (!access.value) return ''
  const host = access.value.host.includes(':') ? `[${access.value.host}]` : access.value.host
  return `${access.value.scheme}://${host}:${access.value.port}`
})

/** local: loopback only · closed: listens wider but nobody else is allowed · open: other machines may connect. */
const accessMode = computed<'local' | 'closed' | 'open'>(() => {
  if (!access.value || access.value.local) return 'local'
  return access.value.allowedIps.length ? 'open' : 'closed'
})

function duration(seconds: number) {
  return seconds % 3600 === 0 ? t('maintenance.access.hours', { count: seconds / 3600 }) : t('maintenance.access.minutes', { count: Math.round(seconds / 60) })
}

const example = `ui:
  host: 0.0.0.0
  port: 7878
  allowed_ips:
    - 192.168.1.20
    - 10.0.0.0/24`
</script>

<template>
  <div>
    <PageHeader :title="t('maintenance.title')" :description="t('maintenance.description')" />

    <div class="grid gap-4 lg:grid-cols-2">
      <UiPanel :title="t('maintenance.password')" :description="t('maintenance.passwordHelp')">
        <form class="space-y-3" @submit.prevent="changePassword">
          <UiInput v-model="password.current" type="password" :label="t('maintenance.current')" autocomplete="current-password" required />
          <UiInput v-model="password.next" type="password" :label="t('maintenance.new')" autocomplete="new-password" minlength="12" required />
          <UiInput v-model="password.confirm" type="password" :label="t('maintenance.confirm')" autocomplete="new-password" minlength="12" required />
          <p v-if="passwordFeedback" class="text-[13px]" :class="passwordFeedback.tone === 'ok' ? 'text-ok' : 'text-bad'">{{ passwordFeedback.text }}</p>
          <UiButton type="submit" variant="primary" :icon="IconKeyRound" :loading="passwordBusy">{{ t('maintenance.changePassword') }}</UiButton>
        </form>
      </UiPanel>

      <UiPanel :title="t('maintenance.updates')" :description="t('maintenance.updatesHelp')">
        <p class="text-sm text-ink-soft">
          {{ t('maintenance.currentVersion') }}: <span class="font-mono text-ink">{{ snapshot?.status.version }}</span>
          <template v-if="latest"> · {{ t('maintenance.latest') }}: <span class="font-mono text-ink">{{ latest }}</span></template>
        </p>
        <p v-if="updateFeedback" class="mt-2 text-[13px] text-bad">{{ updateFeedback.text }}</p>
        <UiButton class="mt-3" :icon="IconRefreshCw" :loading="updateBusy" @click="checkUpdate">{{ t('maintenance.checkUpdate') }}</UiButton>
      </UiPanel>

      <UiPanel v-if="access" class="lg:col-span-2" :title="t('maintenance.access.title')" :description="t('maintenance.access.help')">
        <div class="grid gap-5 lg:grid-cols-2">
          <dl class="grid grid-cols-[auto_1fr] content-start items-baseline gap-x-4 gap-y-2.5 text-sm">
            <dt class="text-ink-faint">{{ t('maintenance.access.mode') }}</dt>
            <dd>
              <UiBadge :tone="accessMode === 'open' ? 'warn' : 'ok'" dot>{{ t(`maintenance.access.${accessMode}`) }}</UiBadge>
            </dd>
            <dt class="text-ink-faint">{{ t('maintenance.access.address') }}</dt>
            <dd class="font-mono text-ink break-all">{{ accessUrl }}</dd>
            <dt class="text-ink-faint">{{ t('maintenance.access.allowed') }}</dt>
            <dd>
              <ul v-if="access.allowedIps.length" class="flex flex-wrap gap-1.5">
                <li v-for="ip in access.allowedIps" :key="ip" class="rounded-control border border-line bg-raised px-1.5 py-0.5 font-mono text-xs text-ink">{{ ip }}</li>
              </ul>
              <span v-else class="text-ink-soft">{{ t('maintenance.access.allowedNone') }}</span>
              <p v-if="access.local && access.allowedIps.length" class="mt-1.5 text-xs text-ink-faint">{{ t('maintenance.access.allowedUnused') }}</p>
            </dd>
            <template v-if="access.scheme === 'https'">
              <dt class="text-ink-faint">{{ t('maintenance.access.certificate') }}</dt>
              <dd class="text-ink-soft">{{ t(access.customCertificate ? 'maintenance.access.ownCertificate' : 'maintenance.access.selfSigned') }}</dd>
            </template>
            <dt class="text-ink-faint">{{ t('maintenance.access.session') }}</dt>
            <dd class="text-ink-soft">{{ t('maintenance.access.sessionValue', { idle: duration(access.sessionIdleSec), lifetime: duration(access.sessionLifetimeSec) }) }}</dd>
          </dl>
          <div class="space-y-3">
            <div>
              <p class="mb-1.5 text-[13px] text-ink-soft">{{ t('maintenance.access.file') }}</p>
              <CodeBlock :code="access.configPath" />
            </div>
            <div>
              <p class="mb-1.5 text-[13px] text-ink-soft">{{ t('maintenance.access.example') }}</p>
              <CodeBlock :code="example" />
            </div>
            <p class="text-[13px] text-ink-faint">{{ t('maintenance.access.restart') }}</p>
          </div>
        </div>
      </UiPanel>
    </div>

  </div>
</template>
