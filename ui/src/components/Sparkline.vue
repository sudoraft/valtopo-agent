<script setup lang="ts">
import { computed } from 'vue'

// Tiny line chart for a recent series (no axes). With "max" the scale is fixed (percentages); otherwise it follows
// the data. Fewer than two points draw nothing.
const props = withDefaults(defineProps<{ values: number[], max?: number, color?: string, height?: number, label?: string }>(), {
  color: 'var(--accent)',
  height: 28,
})

const WIDTH = 120
const path = computed(() => {
  const values = props.values
  if (values.length < 2) return ''
  const top = props.max ?? Math.max(...values, 1)
  const step = WIDTH / (values.length - 1)
  const y = (value: number) => props.height - 2 - (Math.min(value, top) / top) * (props.height - 4)
  return values.map((value, index) => `${index === 0 ? 'M' : 'L'}${(index * step).toFixed(1)},${y(value).toFixed(1)}`).join(' ')
})
const area = computed(() => (path.value ? `${path.value} L${WIDTH},${props.height} L0,${props.height} Z` : ''))
</script>

<template>
  <svg
    :viewBox="`0 0 ${WIDTH} ${height}`"
    preserveAspectRatio="none"
    class="block w-full overflow-visible"
    :style="{ height: `${height}px` }"
    :role="label ? 'img' : undefined"
    :aria-label="label"
    :aria-hidden="label ? undefined : 'true'"
  >
    <path v-if="area" :d="area" :style="{ fill: color, opacity: 0.12 }" />
    <path v-if="path" :d="path" fill="none" stroke-width="1.5" vector-effect="non-scaling-stroke" stroke-linejoin="round" :style="{ stroke: color }" />
  </svg>
</template>
