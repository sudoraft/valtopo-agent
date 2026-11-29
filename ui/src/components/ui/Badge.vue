<script setup lang="ts">
import type { Component } from 'vue'

export type Tone = 'neutral' | 'accent' | 'ok' | 'warn' | 'bad' | 'violet' | 'blue'

// Small label for states, kinds and counts.
withDefaults(defineProps<{
  tone?: Tone
  icon?: Component
  /** Shows a colored dot on the left (state badges). */
  dot?: boolean
}>(), { tone: 'neutral' })

const toneClasses: Record<Tone, string> = {
  neutral: 'bg-ink-faint/12 text-ink-soft',
  accent: 'bg-accent/12 text-accent-strong',
  ok: 'bg-ok/12 text-ok',
  warn: 'bg-warn/14 text-warn',
  bad: 'bg-bad/12 text-bad',
  violet: 'bg-violet/14 text-violet',
  blue: 'bg-blue/12 text-blue',
}
</script>

<template>
  <span class="inline-flex h-5.5 items-center gap-1.5 rounded-full px-2 text-xs font-medium whitespace-nowrap" :class="toneClasses[tone]">
    <span v-if="dot" class="size-1.5 rounded-full bg-current" />
    <component :is="icon" v-else-if="icon" class="size-3.5" />
    <slot />
  </span>
</template>
