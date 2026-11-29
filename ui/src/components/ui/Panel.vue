<script setup lang="ts">
// Surface panel that groups content; with a title it gets a header row and an "actions" slot on the right.
defineProps<{
  title?: string
  description?: string
  /** Removes the inner padding (for tables that touch the edges). */
  flush?: boolean
}>()
</script>

<template>
  <section class="rounded-panel border border-line bg-surface shadow-panel">
    <header v-if="title || $slots.actions" class="flex items-start justify-between gap-4 border-b border-line px-5 py-3.5">
      <div class="min-w-0">
        <h2 class="text-[15px] font-semibold text-ink">{{ title }}</h2>
        <p v-if="description" class="mt-0.5 text-[13px] text-ink-faint">{{ description }}</p>
      </div>
      <div v-if="$slots.actions" class="flex shrink-0 items-center gap-2">
        <slot name="actions" />
      </div>
    </header>
    <div :class="flush ? '' : 'p-5'">
      <slot />
    </div>
  </section>
</template>
