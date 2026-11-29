<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Health } from '@/lib/model'

// Colored dot for a health state, with the state as tooltip text.
defineProps<{ health: Health }>()
const { t } = useI18n()
const classes: Record<Health, string> = { healthy: 'bg-ok', warning: 'bg-warn', critical: 'bg-bad', offline: 'bg-off', unknown: 'bg-off' }
</script>

<template>
  <span class="inline-block size-2 shrink-0 rounded-full" :class="classes[health]" :title="t(`health.${health}`)" />
</template>
