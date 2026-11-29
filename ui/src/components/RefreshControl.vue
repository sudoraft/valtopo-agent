<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { now } from '@/lib/clock'
import { lastRefresh, REFRESH_OPTIONS, refreshSeconds, refreshSnapshot } from '@/lib/state'
import UiButton from './ui/Button.vue'
import IconRefreshCw from '~icons/lucide/refresh-cw'

// Refresh controls: how often the page updates itself, when it last did and when it will next, plus a manual refresh.
const { t } = useI18n()
const id = useId()

const age = computed(() => (lastRefresh.value ? Math.max(0, Math.round((now.value.getTime() - lastRefresh.value) / 1000)) : null))
const next = computed(() => (refreshSeconds.value > 0 && age.value !== null ? Math.max(0, refreshSeconds.value - age.value) : null))

function label(seconds: number) {
  if (seconds === 0) return t('refresh.off')
  return seconds < 60 ? t('refresh.seconds', { count: seconds }) : t('refresh.minutes', { count: seconds / 60 })
}
</script>

<template>
  <div class="flex items-center gap-2 rounded-control border border-line bg-surface py-0.5 pr-0.5 pl-2.5 text-xs text-ink-faint">
    <span class="tabular hidden sm:inline">
      <template v-if="age !== null">{{ t('refresh.updated', { seconds: age }) }}</template>
      <template v-if="next !== null"> · {{ t('refresh.next', { seconds: next }) }}</template>
    </span>
    <label :for="id" class="sr-only">{{ t('refresh.label') }}</label>
    <select
      :id="id"
      v-model.number="refreshSeconds"
      :title="t('refresh.label')"
      class="h-7 rounded-[5px] border border-line bg-raised px-1.5 text-xs text-ink"
    >
      <option v-for="seconds in REFRESH_OPTIONS" :key="seconds" :value="seconds">{{ label(seconds) }}</option>
    </select>
    <UiButton size="sm" variant="ghost" icon-only :icon="IconRefreshCw" :label="t('common.refresh')" @click="refreshSnapshot()" />
  </div>
</template>
