<script setup lang="ts">
import { computed } from 'vue'

// Usage bar (0–100) that turns amber and red as it fills up.
const props = defineProps<{ label?: string, value: number, display?: string }>()

const colorClass = computed(() => {
  if (props.value >= 90) return 'bg-bad'
  if (props.value >= 75) return 'bg-warn'
  return 'bg-accent'
})
</script>

<template>
  <div>
    <div v-if="label || display" class="flex items-baseline justify-between gap-3 text-[13px]">
      <span class="truncate text-ink-soft">{{ label }}</span>
      <span class="tabular font-mono text-ink">{{ display ?? `${Math.round(value)}%` }}</span>
    </div>
    <div
      class="h-1.5 overflow-hidden rounded-full bg-ink-faint/16"
      :class="label || display ? 'mt-1.5' : ''"
      role="meter"
      :aria-label="label"
      :aria-valuenow="value"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <div class="h-full rounded-full transition-[width] duration-500" :class="colorClass" :style="{ width: `${Math.min(100, Math.max(0, value))}%` }" />
    </div>
  </div>
</template>
