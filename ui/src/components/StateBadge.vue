<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { CollectorState } from '@/lib/types'
import UiBadge, { type Tone } from './ui/Badge.vue'

// Badge for a collector state (ok, permission denied, disabled, not supported, pending).
defineProps<{ state: CollectorState }>()
const { t } = useI18n()
const tones: Record<string, Tone> = { ok: 'ok', denied: 'bad', disabled: 'neutral', unsupported: 'neutral', '': 'neutral' }
</script>

<template>
  <UiBadge :tone="tones[state] ?? 'neutral'" dot>{{ t(`state.${state || 'pending'}`) }}</UiBadge>
</template>
