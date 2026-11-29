<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { summary } from '@/lib/describe'
import type { MapNode } from '@/lib/model'
import type { Disk } from '@/lib/types'
import HealthDot from '../HealthDot.vue'
import NodeIcon from '../NodeIcon.vue'
import UiMeter from '../ui/Meter.vue'

// One item on the map, drawn like the panel's flat-view tile: icon, mono name, one-line summary and a health dot.
// Disks also show their usage bar. The element carries data-node-id so connection lines can find it.
defineProps<{ node: MapNode, selected: boolean, dimmed: boolean }>()
const emit = defineEmits<{ select: [id: string] }>()
const { t, locale } = useI18n()
</script>

<template>
  <button
    type="button"
    :data-node-id="node.id"
    class="flex w-56 max-w-full flex-col gap-1.5 rounded-control border bg-surface p-2 text-left transition-[opacity,border-color] hover:border-line-strong"
    :class="[selected ? 'border-violet ring-2 ring-violet/60' : 'border-line', dimmed ? 'opacity-30' : '']"
    @click="emit('select', node.id)"
  >
    <span class="flex w-full items-center gap-2.5">
      <NodeIcon :kind="node.kind" />
      <span class="min-w-0 flex-1">
        <span class="block truncate font-mono text-[13px] font-medium text-ink">{{ node.name }}</span>
        <span class="block truncate text-xs text-ink-faint">{{ summary(node, t, locale) }}</span>
      </span>
      <HealthDot :health="node.health" />
    </span>
    <UiMeter v-if="node.kind === 'disk'" :value="(node.record as Disk).usedPct" />
  </button>
</template>
