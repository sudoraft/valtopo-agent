<script setup lang="ts">
import { useClipboard } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import IconCheck from '~icons/lucide/check'
import IconCopy from '~icons/lucide/copy'

// Monospace block with a copy button (commands, JSON).
const props = defineProps<{ code: string, maxHeight?: string }>()
const { t } = useI18n()
const { copy, copied } = useClipboard({ legacy: true })
</script>

<template>
  <div class="group relative">
    <pre
      class="overflow-auto rounded-control border border-line bg-raised px-3 py-2.5 font-mono text-xs leading-relaxed text-ink-soft"
      :class="maxHeight"
    >{{ props.code }}</pre>
    <button
      type="button"
      class="absolute top-1.5 right-1.5 flex size-7 items-center justify-center rounded-control border border-line bg-surface text-ink-faint opacity-0 transition-opacity group-hover:opacity-100 focus:opacity-100"
      :aria-label="t('common.copy')"
      :title="t('common.copy')"
      @click="copy(props.code)"
    >
      <IconCheck v-if="copied" class="size-3.5 text-ok" />
      <IconCopy v-else class="size-3.5" />
    </button>
  </div>
</template>
