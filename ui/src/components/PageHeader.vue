<script setup lang="ts">
// Page title, description and actions, as on every panel page.
defineProps<{ title: string, description?: string }>()
</script>

<template>
  <div class="mb-6 flex flex-wrap items-end justify-between gap-4">
    <div class="min-w-0">
      <h1 class="text-2xl font-semibold text-ink">{{ title }}</h1>
      <p v-if="description" class="mt-1 max-w-3xl text-sm text-ink-soft">{{ description }}</p>
    </div>
    <div v-if="$slots.default" class="flex flex-wrap items-center gap-2">
      <slot />
    </div>
  </div>
</template>
