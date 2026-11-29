<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError } from '@/lib/api'
import { refreshSnapshot } from '@/lib/state'
import UiButton from './ui/Button.vue'
import UiInput from './ui/Input.vue'
import UiPanel from './ui/Panel.vue'
import IconSave from '~icons/lucide/save'

// The name this machine should have in the Valtopo panel. The hostname stays as reported; a name set in the panel
// itself takes precedence over this suggestion.
const props = defineProps<{ current: string, hostname: string }>()
const { t } = useI18n()
const name = ref(props.current)
const saving = ref(false)
const feedback = ref<{ tone: 'ok' | 'bad', text: string } | null>(null)
watch(() => props.current, (value) => { name.value = value })

async function save() {
  saving.value = true
  feedback.value = null
  try {
    await api.put('/api/display-name', { displayName: name.value })
    await refreshSnapshot()
    feedback.value = { tone: 'ok', text: t('displayName.saved') }
  }
  catch (err) {
    feedback.value = { tone: 'bad', text: t(`errors.${err instanceof ApiError ? err.key : 'network'}`) }
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <UiPanel :title="t('displayName.title')" :description="t('displayName.description')">
    <form class="space-y-3" @submit.prevent="save">
      <UiInput v-model="name" :label="t('displayName.label')" :placeholder="hostname" maxlength="200" />
      <p class="text-xs text-ink-faint">{{ t('displayName.hint', { hostname }) }}</p>
      <p v-if="feedback" class="text-[13px]" :class="feedback.tone === 'ok' ? 'text-ok' : 'text-bad'">{{ feedback.text }}</p>
      <UiButton type="submit" size="sm" variant="primary" :icon="IconSave" :loading="saving">{{ t('common.save') }}</UiButton>
    </form>
  </UiPanel>
</template>
