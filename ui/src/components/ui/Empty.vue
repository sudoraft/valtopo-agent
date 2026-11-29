<script setup lang="ts">
import type { Component } from 'vue'

// Empty state on the contour background used across the Valtopo panel.
defineProps<{ icon: Component, title: string, description?: string }>()
</script>

<template>
  <div class="contour-bg relative flex flex-col items-center justify-center overflow-hidden rounded-panel px-6 py-14 text-center">
    <div class="pointer-events-none absolute inset-0 bg-radial from-surface from-25% to-transparent to-75%" />
    <div class="relative flex max-w-sm flex-col items-center">
      <span class="flex size-11 items-center justify-center rounded-panel border border-line bg-raised text-ink-soft">
        <component :is="icon" class="size-5" />
      </span>
      <h3 class="mt-4 text-base font-semibold text-ink">{{ title }}</h3>
      <p v-if="description" class="mt-1.5 text-sm text-ink-soft">{{ description }}</p>
      <div v-if="$slots.default" class="mt-5 flex flex-wrap items-center justify-center gap-2">
        <slot />
      </div>
    </div>
  </div>
</template>
