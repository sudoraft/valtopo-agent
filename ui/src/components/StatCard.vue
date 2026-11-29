<script setup lang="ts">
import type { Component } from 'vue'
import Sparkline from './Sparkline.vue'
import UiMeter from './ui/Meter.vue'

// Summary card on the overview: a big value, a caption, an optional usage bar and an optional recent trend.
defineProps<{ icon: Component, label: string, value: string, caption?: string, meter?: number, trend?: number[], trendMax?: number, trendLabel?: string }>()
</script>

<template>
  <article class="rounded-panel border border-line bg-surface p-4 shadow-panel">
    <p class="flex items-center gap-2 text-[13px] font-medium text-ink-soft">
      <component :is="icon" class="size-4 text-ink-faint" />{{ label }}
    </p>
    <p class="tabular mt-2 font-display text-[28px] leading-none font-semibold text-ink">{{ value }}</p>
    <p v-if="caption" class="mt-2 truncate text-xs text-ink-faint">{{ caption }}</p>
    <UiMeter v-if="meter !== undefined" :value="meter" class="mt-3" />
    <div v-if="trend && trend.length > 1" class="mt-3">
      <Sparkline :values="trend" :max="trendMax" :label="trendLabel" />
    </div>
  </article>
</template>
