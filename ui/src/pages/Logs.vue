<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import CodeBlock from '@/components/CodeBlock.vue'
import PageHeader from '@/components/PageHeader.vue'
import UiButton from '@/components/ui/Button.vue'
import UiPanel from '@/components/ui/Panel.vue'
import { api, errorKey } from '@/lib/api'
import { dateTime } from '@/lib/format'
import type { AuditEntry } from '@/lib/types'
import IconRefreshCw from '~icons/lucide/refresh-cw'

// Logs: the agent log (English, as written for operators) and the audit log of changes made here or via the CLI.
const { t, te, locale } = useI18n()
const logs = ref<{ lines: string[], audit: AuditEntry[] } | null>(null)
const loading = ref(false)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    logs.value = await api.get('/api/logs')
  }
  catch (err) {
    error.value = t(errorKey(err))
  }
  finally {
    loading.value = false
  }
}
onMounted(load)
</script>

<template>
  <div>
    <PageHeader :title="t('logs.title')" :description="t('logs.description')">
      <UiButton :icon="IconRefreshCw" :loading="loading" @click="load">{{ t('common.refresh') }}</UiButton>
    </PageHeader>
    <p v-if="error" class="mb-4 rounded-control bg-bad/10 px-3 py-2 text-sm text-bad" role="alert">{{ error }}</p>
    <div v-if="logs" class="grid gap-4">
      <UiPanel :title="t('logs.agent')">
        <CodeBlock :code="logs.lines.join('\n') || '—'" max-height="max-h-[45vh]" />
      </UiPanel>
      <UiPanel :title="t('logs.audit')" flush>
        <div class="overflow-x-auto">
          <table class="w-full min-w-[640px] text-sm">
            <thead>
              <tr class="border-b border-line text-left text-xs text-ink-faint">
                <th class="px-5 py-2.5 font-medium">{{ t('logs.at') }}</th>
                <th class="px-5 py-2.5 font-medium">{{ t('logs.actor') }}</th>
                <th class="px-5 py-2.5 font-medium">{{ t('logs.action') }}</th>
                <th class="px-5 py-2.5 font-medium">{{ t('logs.detail') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-line">
              <tr v-for="entry in logs.audit" :key="entry.at + entry.action">
                <td class="px-5 py-2 text-[13px] whitespace-nowrap text-ink-soft">{{ dateTime(entry.at, locale) }}</td>
                <td class="px-5 py-2 font-mono text-xs text-ink-soft">{{ entry.actor }}</td>
                <td class="px-5 py-2 text-ink">{{ te(`audit.${entry.action}`) ? t(`audit.${entry.action}`) : entry.action }}</td>
                <td class="px-5 py-2 font-mono text-xs break-all text-ink-faint">{{ entry.detail }}</td>
              </tr>
              <tr v-if="!logs.audit.length"><td colspan="4" class="px-5 py-4 text-sm text-ink-faint">—</td></tr>
            </tbody>
          </table>
        </div>
      </UiPanel>
    </div>
  </div>
</template>
