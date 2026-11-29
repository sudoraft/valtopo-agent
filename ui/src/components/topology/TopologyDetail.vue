<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { facts } from '@/lib/describe'
import { bytes, duration, percent } from '@/lib/format'
import type { Health, MapNode } from '@/lib/model'
import type { Snapshot } from '@/lib/types'
import NodeIcon from '../NodeIcon.vue'
import UiBadge, { type Tone } from '../ui/Badge.vue'
import UiButton from '../ui/Button.vue'
import UiMeter from '../ui/Meter.vue'
import IconX from '~icons/lucide/x'

// Detail panel of the selected node (or of the machine itself).
const props = defineProps<{ node: MapNode | null, snapshot: Snapshot, hostHealth: Health }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()

const tones: Record<Health, Tone> = { healthy: 'ok', warning: 'warn', critical: 'bad', offline: 'neutral', unknown: 'neutral' }
const host = computed(() => props.snapshot.host)
const sample = computed(() => props.snapshot.latest.sample)
</script>

<template>
  <aside class="rounded-panel border border-line bg-surface shadow-panel">
    <header class="flex items-start gap-3 border-b border-line p-4">
      <NodeIcon :kind="node?.kind ?? 'host'" size="lg" />
      <div class="min-w-0 flex-1">
        <p class="truncate font-mono text-sm font-semibold text-ink">{{ node?.name ?? host?.hostname }}</p>
        <p class="mt-0.5 flex items-center gap-2 text-xs text-ink-faint">
          {{ t(`kind.${node?.kind ?? 'host'}`) }}
          <UiBadge :tone="tones[node?.health ?? hostHealth]" dot>{{ t(`health.${node?.health ?? hostHealth}`) }}</UiBadge>
        </p>
      </div>
      <UiButton variant="ghost" size="sm" icon-only :icon="IconX" :label="t('common.close')" @click="emit('close')" />
    </header>

    <div class="space-y-4 p-4">
      <template v-if="!node">
        <UiMeter v-if="sample.cpu" :label="t('overview.cpu')" :value="sample.cpu.usage" :display="percent(sample.cpu.usage, locale)" />
        <UiMeter v-if="sample.memory" :label="t('overview.memory')" :value="sample.memory.usedPct" :display="percent(sample.memory.usedPct, locale)" />
        <dl v-if="host" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-[13px]">
          <dt class="text-ink-faint">{{ t('overview.os') }}</dt><dd class="text-ink">{{ host.os }} {{ host.osVersion }}</dd>
          <dt class="text-ink-faint">{{ t('overview.kernel') }}</dt><dd class="truncate font-mono text-ink">{{ host.kernel }}</dd>
          <dt class="text-ink-faint">{{ t('overview.cpuModel') }}</dt><dd class="text-ink">{{ host.cpuModel || '—' }}</dd>
          <dt class="text-ink-faint">{{ t('overview.memoryTotal') }}</dt><dd class="font-mono text-ink">{{ sample.memory ? bytes(sample.memory.totalBytes, locale) : '—' }}</dd>
          <dt class="text-ink-faint">{{ t('overview.uptime') }}</dt><dd class="text-ink">{{ duration(host.uptimeSec, { d: t('units.days'), h: t('units.hours'), m: t('units.minutes') }) }}</dd>
          <dt class="text-ink-faint">{{ t('overview.ips') }}</dt><dd class="font-mono text-xs leading-5 break-all text-ink">{{ host.ips.join(', ') || '—' }}</dd>
        </dl>
      </template>
      <dl v-else class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-[13px]">
        <template v-for="fact in facts(node, t, locale)" :key="fact.label">
          <dt class="text-ink-faint">{{ fact.label }}</dt>
          <dd class="break-all text-ink" :class="fact.mono ? 'font-mono text-xs leading-5' : ''">{{ fact.value }}</dd>
        </template>
      </dl>
      <UiButton v-if="node?.kind === 'packages'" size="sm" to="/inventory?kind=package">{{ t('topology.browsePackages') }}</UiButton>
    </div>
  </aside>
</template>
