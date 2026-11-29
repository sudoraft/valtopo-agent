<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import CodeBlock from '@/components/CodeBlock.vue'
import PageHeader from '@/components/PageHeader.vue'
import UiButton from '@/components/ui/Button.vue'
import UiPanel from '@/components/ui/Panel.vue'
import { api, errorKey } from '@/lib/api'
import IconRefreshCw from '~icons/lucide/refresh-cw'

// Preview: the exact JSON of the next delivery, so anyone can see what leaves this machine.
const { t } = useI18n()
const preview = ref<{ report: string, inventory: string } | null>(null)
const loading = ref(false)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    preview.value = await api.get('/api/preview')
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
    <PageHeader :title="t('preview.title')" :description="t('preview.description')">
      <UiButton :icon="IconRefreshCw" :loading="loading" @click="load">{{ t('common.refresh') }}</UiButton>
    </PageHeader>
    <p v-if="error" class="mb-4 rounded-control bg-bad/10 px-3 py-2 text-sm text-bad" role="alert">{{ error }}</p>
    <div v-if="preview" class="grid gap-4 xl:grid-cols-2">
      <UiPanel :title="t('preview.report')" description="POST /v1/report">
        <CodeBlock :code="preview.report" max-height="max-h-[65vh]" />
      </UiPanel>
      <UiPanel :title="t('preview.inventory')" description="POST /v1/inventory">
        <CodeBlock v-if="preview.inventory" :code="preview.inventory" max-height="max-h-[65vh]" />
        <p v-else class="text-sm text-ink-faint">{{ t('preview.noInventory') }}</p>
      </UiPanel>
    </div>
  </div>
</template>
