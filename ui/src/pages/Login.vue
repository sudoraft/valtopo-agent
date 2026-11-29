<script setup lang="ts">
import { useIntervalFn } from '@vueuse/core'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import BrandLogo from '@/components/BrandLogo.vue'
import LocaleMenu from '@/components/LocaleMenu.vue'
import ThemeToggle from '@/components/ThemeToggle.vue'
import UiButton from '@/components/ui/Button.vue'
import UiInput from '@/components/ui/Input.vue'
import { api, ApiError, errorKey, setCsrf } from '@/lib/api'
import { loadSession, session } from '@/lib/state'
import IconBadgeCheck from '~icons/lucide/badge-check'
import IconBoxes from '~icons/lucide/boxes'
import IconCloudOff from '~icons/lucide/cloud-off'
import IconEye from '~icons/lucide/eye'
import IconGithub from '~icons/lucide/github'
import IconKeyRound from '~icons/lucide/key-round'
import IconLock from '~icons/lucide/lock'
import IconShieldCheck from '~icons/lucide/shield-check'
import IconTerminal from '~icons/lucide/terminal'
import IconUnplug from '~icons/lucide/unplug'
import IconUser from '~icons/lucide/user'
import IconWaypoints from '~icons/lucide/waypoints'

// Sign-in page, split like the panel's: on the left what this agent is and how it treats the machine, on the right
// the form with the help an administrator needs (where the password comes from, how to reset it, how to reach the
// UI from another computer).
const { t } = useI18n()
const router = useRouter()

const username = ref('admin')
const password = ref('')
const error = ref('')
const loading = ref(false)
const wait = ref(session.lockedSeconds)
/** Port of this UI (ui.port in config.yaml), for the SSH tunnel hint. */
const uiPort = window.location.port || (window.location.protocol === 'https:' ? '443' : '80')
const waitText = computed(() => (wait.value > 0 ? t('login.wait', { seconds: wait.value }) : ''))
// The lockout counts down so the text never asks to wait longer than needed.
useIntervalFn(() => {
  if (wait.value > 0) wait.value--
}, 1000)

/** Leaves the sign-in page. Only a path inside this UI is accepted as the target, never another site. */
function leave() {
  const target = router.currentRoute.value.query.redirect
  router.replace(typeof target === 'string' && /^\/(?![/\\])/.test(target) ? target : '/')
}

// After signing out, or when the session expired, the server has dropped the old session together with its CSRF
// token: a fresh anonymous session is needed before the form can be sent. A session that is still signed in (signed
// in from another tab, or a sign-out that did not reach the agent) goes straight back to the application.
onMounted(async () => {
  await loadSession().catch(() => {})
  wait.value = session.lockedSeconds
  if (session.authenticated) leave()
})

async function submit() {
  error.value = ''
  loading.value = true
  const send = () => api.post<{ csrf: string, user: string }>('/api/login', { username: username.value, password: password.value })
  try {
    // A session that expired while the page was open is renewed once, instead of asking for a reload.
    const result = await send().catch(async (err) => {
      if (!(err instanceof ApiError) || err.key !== 'csrf') throw err
      await loadSession()
      return send()
    })
    setCsrf(result.csrf)
    Object.assign(session, { authenticated: true, csrf: result.csrf, user: result.user })
    leave()
  }
  catch (err) {
    error.value = t(errorKey(err))
    wait.value = err instanceof ApiError ? err.retryAfter ?? 0 : 0
  }
  finally {
    loading.value = false
    password.value = ''
  }
}

const features = [
  { icon: IconWaypoints, key: 'topology' },
  { icon: IconBoxes, key: 'containers' },
  { icon: IconCloudOff, key: 'standalone' },
  { icon: IconUnplug, key: 'outbound' },
  { icon: IconShieldCheck, key: 'control' },
  { icon: IconLock, key: 'privacy' },
  { icon: IconEye, key: 'transparent' },
  { icon: IconBadgeCheck, key: 'signed' },
] as const
</script>

<template>
  <div class="grid min-h-screen lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
    <section class="contour-bg relative hidden flex-col justify-between gap-10 overflow-hidden border-r border-line bg-surface p-10 lg:flex xl:p-14">
      <div class="flex items-center gap-2.5">
        <BrandLogo :size="30" />
        <span class="font-display text-lg font-semibold text-ink">Valtopo</span>
        <span class="rounded-full border border-line px-2 py-0.5 text-[11px] font-medium text-ink-soft">Agent</span>
        <span class="rounded-full bg-accent-wash px-2 py-0.5 text-[11px] font-medium text-accent-strong">{{ t('login.openSource') }}</span>
      </div>

      <div class="relative max-w-xl">
        <h1 class="text-[32px] leading-tight font-semibold text-ink">{{ t('login.headline') }}</h1>
        <p class="mt-3 text-[15px] leading-relaxed text-ink-soft">{{ t('login.intro') }}</p>
        <ul class="mt-8 grid gap-x-6 gap-y-4 sm:grid-cols-2">
          <li v-for="feature in features" :key="feature.key" class="flex items-start gap-3">
            <span class="flex size-8 shrink-0 items-center justify-center rounded-control bg-accent-wash text-accent"><component :is="feature.icon" class="size-4" /></span>
            <span>
              <span class="block text-sm font-semibold text-ink">{{ t(`login.features.${feature.key}.title`) }}</span>
              <span class="mt-0.5 block text-[13px] leading-snug text-ink-soft">{{ t(`login.features.${feature.key}.text`) }}</span>
            </span>
          </li>
        </ul>
      </div>

      <div class="flex flex-wrap items-center gap-x-4 gap-y-1 font-mono text-xs text-ink-faint">
        <span>{{ session.hostname }}</span>
        <span>v{{ session.version }}</span>
        <span>MIT</span>
        <span class="inline-flex items-center gap-1"><IconGithub class="size-3.5" />github.com/sudoraft/valtopo-agent</span>
      </div>
    </section>

    <section class="relative flex items-center justify-center p-6 sm:p-10">
      <div class="absolute top-4 right-4 flex items-center gap-1"><LocaleMenu /><ThemeToggle /></div>
      <div class="w-full max-w-sm">
        <div class="mb-6 flex items-center gap-2.5 lg:hidden"><BrandLogo :size="28" /><span class="font-display text-lg font-semibold">Valtopo Agent</span></div>
        <h2 class="text-2xl font-semibold text-ink">{{ t('login.title') }}</h2>
        <p class="mt-1 text-sm text-ink-soft">{{ t('login.subtitle', { host: session.hostname }) }}</p>

        <form class="mt-6 space-y-4" @submit.prevent="submit">
          <UiInput v-model="username" :icon="IconUser" :label="t('login.username')" autocomplete="username" required />
          <UiInput v-model="password" :icon="IconKeyRound" type="password" :label="t('login.password')" autocomplete="current-password" required autofocus />
          <p v-if="error" class="rounded-control border border-bad/30 bg-bad/8 px-3 py-2 text-[13px] text-bad" role="alert">{{ error }} {{ waitText }}</p>
          <UiButton type="submit" variant="primary" size="lg" :loading="loading" class="w-full">{{ t('login.submit') }}</UiButton>
        </form>

        <div class="mt-8 space-y-4 border-t border-line pt-6 text-[13px] text-ink-soft">
          <div>
            <p class="font-medium text-ink">{{ t('login.help.passwordTitle') }}</p>
            <p class="mt-1">{{ t('login.help.passwordText') }}</p>
          </div>
          <div>
            <p class="font-medium text-ink">{{ t('login.help.forgotTitle') }}</p>
            <p class="mt-1">{{ t('login.help.forgotText') }}</p>
            <pre class="mt-2 overflow-x-auto rounded-control border border-line bg-raised px-3 py-2 font-mono text-xs text-ink-soft"><IconTerminal class="mr-1.5 inline size-3.5 align-[-2px]" />sudo valtopo-agent admin reset-password</pre>
          </div>
          <div>
            <p class="font-medium text-ink">{{ t('login.help.remoteTitle') }}</p>
            <p class="mt-1">{{ t('login.help.remoteText', { port: uiPort }) }}</p>
            <pre class="mt-2 overflow-x-auto rounded-control border border-line bg-raised px-3 py-2 font-mono text-xs text-ink-soft">ssh -L {{ uiPort }}:127.0.0.1:{{ uiPort }} {{ session.hostname || 'server' }}</pre>
          </div>
          <p class="flex items-start gap-2 text-xs text-ink-faint"><IconLock class="mt-0.5 size-3.5 shrink-0" />{{ t('login.help.security') }}</p>
        </div>
      </div>
    </section>
  </div>
</template>
