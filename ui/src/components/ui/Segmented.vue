<script setup lang="ts" generic="T extends string">
import type { Component } from 'vue'

// Segmented control: a small group of mutually exclusive options (view switches, filters).
defineProps<{ options: { value: T, label: string, icon?: Component, count?: number }[], label?: string }>()
const model = defineModel<T>({ required: true })
</script>

<template>
  <div class="inline-flex shrink-0 rounded-control border border-line bg-raised p-0.5" role="radiogroup" :aria-label="label">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      role="radio"
      :aria-checked="model === option.value"
      class="inline-flex h-7 items-center gap-1.5 rounded-[5px] px-2.5 text-[13px] font-medium whitespace-nowrap transition-colors"
      :class="model === option.value ? 'bg-surface text-ink shadow-panel' : 'text-ink-faint hover:text-ink-soft'"
      @click="model = option.value"
    >
      <component :is="option.icon" v-if="option.icon" class="size-3.5" />
      {{ option.label }}
      <span v-if="option.count !== undefined" class="rounded-full bg-ink-faint/14 px-1.5 font-mono text-[10.5px] text-ink-soft">{{ option.count }}</span>
    </button>
  </div>
</template>
