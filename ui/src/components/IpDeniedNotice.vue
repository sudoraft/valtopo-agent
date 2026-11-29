<script setup lang="ts">
import { useClipboard } from '@vueuse/core'
import { I18nT, useI18n } from 'vue-i18n'
import { relative } from '@/lib/format'
import IconCheck from '~icons/lucide/check'
import IconCopy from '~icons/lucide/copy'
import IconShieldBan from '~icons/lucide/shield-ban'

// Explains a 403 AGENT_IP_DENIED answer: the server does not accept this machine's IP address because it is not on
// the token's allowed IP list. The fix is made in the Valtopo panel, so the notice names the address the server saw
// and lets the administrator copy it. The agent keeps its queue and continues by itself once the address is allowed.
const props = defineProps<{ ip?: string, at?: string }>()
const { t, locale } = useI18n()
const { copy, copied } = useClipboard({ legacy: true })
</script>

<template>
  <div class="rounded-control border border-bad/30 bg-bad/8 px-3 py-2.5 text-[13px]" role="alert">
    <p class="flex items-center gap-2 font-medium text-bad">
      <IconShieldBan class="size-4 shrink-0" />{{ t('connection.ipDenied.title') }}
    </p>
    <I18nT v-if="props.ip" keypath="connection.ipDenied.text" tag="p" scope="global" class="mt-1.5 text-ink-soft">
      <template #ip>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-control border border-line bg-surface px-1.5 align-baseline font-mono text-xs text-ink hover:border-line-strong"
          :title="t('common.copy')"
          :aria-label="`${t('common.copy')}: ${props.ip}`"
          @click="copy(props.ip)"
        >
          {{ props.ip }}
          <IconCheck v-if="copied" class="size-3 text-ok" />
          <IconCopy v-else class="size-3 text-ink-faint" />
        </button>
      </template>
    </I18nT>
    <p v-else class="mt-1.5 text-ink-soft">{{ t('connection.ipDenied.textUnknown') }}</p>
    <p v-if="props.at" class="mt-1 text-xs text-ink-faint">{{ relative(props.at, locale) }}</p>
  </div>
</template>
