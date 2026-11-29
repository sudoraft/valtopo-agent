<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, forgetSession } from '@/lib/api'
import { allNodes } from '@/lib/model'
import { layers, machineHealth, session, snapshot } from '@/lib/state'
import { connectionMode } from '@/lib/types'
import BrandLogo from './BrandLogo.vue'
import HealthDot from './HealthDot.vue'
import LocaleMenu from './LocaleMenu.vue'
import ThemeToggle from './ThemeToggle.vue'
import UiButton from './ui/Button.vue'
import IconActivity from '~icons/lucide/activity'
import IconEye from '~icons/lucide/eye'
import IconFileText from '~icons/lucide/file-text'
import IconLayoutDashboard from '~icons/lucide/layout-dashboard'
import IconLayers from '~icons/lucide/layers'
import IconLogOut from '~icons/lucide/log-out'
import IconShieldCheck from '~icons/lucide/shield-check'
import IconBoxes from '~icons/lucide/boxes'
import IconWrench from '~icons/lucide/wrench'
import IconWaypoints from '~icons/lucide/waypoints'
import IconCloud from '~icons/lucide/cloud'
import IconHistory from '~icons/lucide/history'

// Two-row header like the panel: brand, machine and connection on top; page tabs below.
const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const status = computed(() => snapshot.value?.status)
// The connection is optional: standalone is shown as a neutral state, not as a problem.
const mode = computed(() => connectionMode(status.value))
const connection = computed(() => ({
  standalone: { tone: 'text-ink-faint', dot: 'bg-off' },
  connected: { tone: 'text-ok', dot: 'bg-ok' },
  waiting: { tone: 'text-warn', dot: 'bg-warn' },
  paused: { tone: 'text-warn', dot: 'bg-warn' },
  disconnecting: { tone: 'text-warn', dot: 'bg-warn' },
  problem: { tone: 'text-bad', dot: 'bg-bad' },
  revoked: { tone: 'text-bad', dot: 'bg-bad' },
}[mode.value]))

const deniedCount = computed(() => snapshot.value?.collectors.filter(item => item.enabled && item.state === 'denied').length ?? 0)
const itemCount = computed(() => allNodes(layers.value).length)

const tabs = computed(() => [
  { to: '/', label: 'nav.overview', icon: IconLayoutDashboard },
  { to: '/topology', label: 'nav.topology', icon: IconWaypoints },
  { to: '/inventory', label: 'nav.inventory', icon: IconBoxes, count: itemCount.value || undefined },
  { to: '/events', label: 'nav.events', icon: IconHistory, alert: snapshot.value?.monitor?.eventCounts24h.critical || undefined },
  { to: '/collectors', label: 'nav.collectors', icon: IconActivity, alert: deniedCount.value || undefined },
  { to: '/privacy', label: 'nav.privacy', icon: IconShieldCheck },
  { to: '/connection', label: 'nav.connection', icon: IconCloud },
  { to: '/preview', label: 'nav.preview', icon: IconEye },
  { to: '/logs', label: 'nav.logs', icon: IconFileText },
  { to: '/maintenance', label: 'nav.maintenance', icon: IconWrench },
])

async function signOut() {
  await api.post('/api/logout').catch(() => {})
  forgetSession()
  session.authenticated = false
  snapshot.value = null
  router.push('/login')
}
</script>

<template>
  <header class="sticky top-0 z-40 border-b border-line bg-surface/95 backdrop-blur">
    <div class="flex h-14 items-center gap-3 px-4 sm:px-6">
      <RouterLink to="/" class="flex items-center gap-2.5">
        <BrandLogo :size="26" />
        <span class="font-display text-[17px] font-semibold tracking-tight text-ink">Valtopo</span>
        <span class="rounded-full border border-line px-2 py-0.5 text-[11px] font-medium text-ink-soft">Agent</span>
      </RouterLink>

      <span class="hidden h-5 w-px bg-line sm:block" />

      <div class="hidden min-w-0 items-center gap-2 sm:flex">
        <IconLayers class="size-4 shrink-0 text-ink-faint" />
        <span class="truncate text-sm text-ink" :class="status?.displayName ? 'font-medium' : 'font-mono'" :title="status?.hostname">{{ status?.displayName || status?.hostname || session.hostname }}</span>
        <span v-if="status?.displayName" class="hidden truncate font-mono text-xs text-ink-faint lg:inline">{{ status.hostname }}</span>
        <HealthDot :health="machineHealth" />
        <span v-if="status?.environmentName" class="truncate rounded-full bg-accent-wash px-2 py-0.5 text-xs font-medium text-accent-strong">
          {{ status.environmentName }}
        </span>
      </div>

      <div class="ml-auto flex items-center gap-1">
        <RouterLink to="/connection" class="mr-2 hidden items-center gap-1.5 rounded-full px-2 py-1 text-xs font-medium hover:bg-raised md:inline-flex" :class="connection.tone">
          <span class="size-1.5 rounded-full" :class="connection.dot" />{{ t(`connection.mode.${mode}`) }}
        </RouterLink>
        <LocaleMenu />
        <ThemeToggle />
        <UiButton variant="ghost" icon-only :icon="IconLogOut" :label="t('header.signOut')" @click="signOut" />
      </div>
    </div>

    <nav class="flex gap-1 overflow-x-auto px-3 sm:px-5" :aria-label="t('header.navigation')">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.to"
        :to="tab.to"
        class="relative flex h-10 shrink-0 items-center gap-2 px-2.5 text-[13px] font-medium transition-colors"
        :class="route.path === tab.to ? 'text-ink' : 'text-ink-faint hover:text-ink-soft'"
      >
        <component :is="tab.icon" class="size-4" />
        {{ t(tab.label) }}
        <span v-if="tab.count" class="rounded-full bg-ink-faint/14 px-1.5 font-mono text-[11px] text-ink-soft">{{ tab.count }}</span>
        <span v-if="tab.alert" class="rounded-full bg-bad/14 px-1.5 font-mono text-[11px] text-bad">{{ tab.alert }}</span>
        <span v-if="route.path === tab.to" class="absolute inset-x-2 bottom-0 h-0.5 rounded-full bg-accent" />
      </RouterLink>
    </nav>
  </header>
</template>
