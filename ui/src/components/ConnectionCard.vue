<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { busy, setPaused } from '@/lib/connection'
import { bytes, dateTime, relative } from '@/lib/format'
import { connectionMode, type Status } from '@/lib/types'
import IpDeniedNotice from './IpDeniedNotice.vue'
import UiBadge, { type Tone } from './ui/Badge.vue'
import UiButton from './ui/Button.vue'
import IconLoader from '~icons/lucide/loader-circle'
import IconPause from '~icons/lucide/pause'
import IconPlay from '~icons/lucide/play'
import IconPlugZap from '~icons/lucide/plug-zap'
import IconSettings from '~icons/lucide/settings-2'
import IconUnplug from '~icons/lucide/unplug'

// Valtopo connection on the overview. The connection is optional: a standalone agent is a normal, healthy state and
// is presented as such, with a way to connect when the administrator wants to.
const props = defineProps<{ status: Status }>()
const { t, locale } = useI18n()

const mode = computed(() => connectionMode(props.status))
const tones: Record<string, Tone> = { standalone: 'neutral', connected: 'ok', waiting: 'warn', problem: 'bad', paused: 'warn', revoked: 'bad', disconnecting: 'warn' }
</script>

<template>
  <section class="rounded-panel border border-line bg-surface shadow-panel">
    <header class="flex items-start justify-between gap-3 border-b border-line px-5 py-3.5">
      <div>
        <h2 class="text-[15px] font-semibold text-ink">{{ t('connection.cardTitle') }}</h2>
        <p class="mt-0.5 text-[13px] text-ink-faint">{{ t('connection.optional') }}</p>
      </div>
      <UiBadge :tone="tones[mode]" dot>{{ t(`connection.mode.${mode}`) }}</UiBadge>
    </header>

    <div class="p-5">
      <!-- Standalone: nothing is sent; connecting is an option, not a requirement -->
      <template v-if="mode === 'standalone'">
        <p class="text-sm text-ink-soft">{{ t('connection.standaloneText') }}</p>
        <div class="mt-4 flex flex-wrap gap-2">
          <UiButton variant="primary" size="sm" :icon="IconPlugZap" to="/connection">{{ t('connection.connect') }}</UiButton>
        </div>
      </template>

      <template v-else-if="mode === 'disconnecting'">
        <p class="flex items-center gap-2 text-sm text-ink-soft"><IconLoader class="size-4 animate-spin" />{{ t('connection.disconnectingText') }}</p>
      </template>

      <template v-else>
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.environment') }}</dt>
          <dd class="text-ink">{{ status.environmentName || '—' }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.lastDelivery') }}</dt>
          <dd class="text-ink" :title="dateTime(status.lastSuccessAt, locale)">{{ relative(status.lastSuccessAt, locale) }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.queue') }}</dt>
          <dd class="text-ink">{{ t('overview.queueValue', { count: status.queueCount, size: bytes(status.queueBytes, locale) }) }}</dd>
        </dl>
        <p v-if="mode === 'paused'" class="mt-3 rounded-control border border-warn/30 bg-warn/8 px-3 py-2 text-[13px] text-warn">{{ t('connection.pausedText') }}</p>
        <p v-else-if="mode === 'revoked'" class="mt-3 rounded-control border border-bad/30 bg-bad/8 px-3 py-2 text-[13px] text-bad">{{ t('connection.revokedText') }}</p>
        <IpDeniedNotice v-else-if="status.ipDenied" class="mt-3" :ip="status.deniedIp" :at="status.lastErrorAt" />
        <p v-else-if="status.lastError" class="mt-3 rounded-control border border-bad/30 bg-bad/8 px-3 py-2 text-[13px] text-bad">
          {{ status.lastError }} · {{ relative(status.lastErrorAt, locale) }}
        </p>
        <div class="mt-4 flex flex-wrap gap-2">
          <UiButton v-if="mode === 'paused'" size="sm" variant="primary" :icon="IconPlay" :loading="busy" @click="setPaused(false)">{{ t('connection.resume') }}</UiButton>
          <UiButton v-else-if="mode !== 'revoked'" size="sm" :icon="IconPause" :loading="busy" @click="setPaused(true)">{{ t('connection.pause') }}</UiButton>
          <UiButton size="sm" variant="ghost" :icon="mode === 'revoked' ? IconPlugZap : IconSettings" to="/connection">
            {{ mode === 'revoked' ? t('connection.connectAgain') : t('connection.manage') }}
          </UiButton>
          <UiButton v-if="mode !== 'revoked'" size="sm" variant="ghost" :icon="IconUnplug" to="/connection#disconnect">{{ t('connection.disconnect') }}</UiButton>
        </div>
      </template>
    </div>
  </section>
</template>
