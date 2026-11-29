<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PageHeader from '@/components/PageHeader.vue'
import UiButton from '@/components/ui/Button.vue'
import UiPanel from '@/components/ui/Panel.vue'
import { api, errorKey } from '@/lib/api'
import type { Privacy } from '@/lib/types'
import IconSave from '~icons/lucide/save'
import IconShieldCheck from '~icons/lucide/shield-check'

// Privacy: glob patterns for mount points, network interfaces and packages that are never sent.
const { t } = useI18n()
const form = reactive({ mounts: '', interfaces: '', packages: '' })
const saving = ref(false)
const saved = ref(false)
const error = ref('')
/** Saving stays off until the current patterns are loaded: saving an empty form would drop every pattern. */
const loaded = ref(false)

function apply(value: Privacy) {
  form.mounts = value.mounts.join('\n')
  form.interfaces = value.interfaces.join('\n')
  form.packages = value.packages.join('\n')
}

onMounted(async () => {
  try {
    apply(await api.get<Privacy>('/api/privacy'))
    loaded.value = true
  }
  catch (err) {
    error.value = t(errorKey(err))
  }
})

async function save() {
  saving.value = true
  error.value = ''
  try {
    const lines = (text: string) => text.split('\n').map(line => line.trim()).filter(Boolean)
    apply(await api.put<Privacy>('/api/privacy', { mounts: lines(form.mounts), interfaces: lines(form.interfaces), packages: lines(form.packages) }))
    saved.value = true
    setTimeout(() => { saved.value = false }, 2500)
  }
  catch (err) {
    error.value = t(errorKey(err))
  }
  finally {
    saving.value = false
  }
}

const fields = [
  { key: 'mounts', placeholder: '/mnt/backup\n/media/*' },
  { key: 'interfaces', placeholder: 'tailscale0\nwg*' },
  { key: 'packages', placeholder: 'internal-*' },
] as const
</script>

<template>
  <div>
    <PageHeader :title="t('privacy.title')" :description="t('privacy.description')">
      <span v-if="saved" class="text-sm text-ok">{{ t('common.saved') }}</span>
      <UiButton variant="primary" :icon="IconSave" :loading="saving" :disabled="!loaded" @click="save">{{ t('common.save') }}</UiButton>
    </PageHeader>
    <p v-if="error" class="mb-4 rounded-control bg-bad/10 px-3 py-2 text-sm text-bad" role="alert">{{ error }}</p>

    <p class="mb-4 flex items-start gap-2.5 rounded-panel border border-accent/30 bg-accent-wash px-4 py-3 text-sm text-ink">
      <IconShieldCheck class="mt-0.5 size-4 shrink-0 text-accent" />{{ t('privacy.never') }}
    </p>

    <div class="grid gap-4 lg:grid-cols-3">
      <UiPanel v-for="field in fields" :key="field.key" :title="t(`privacy.${field.key}.title`)" :description="t(`privacy.${field.key}.description`)">
        <textarea
          v-model="form[field.key]"
          rows="7"
          :placeholder="field.placeholder"
          :aria-label="t(`privacy.${field.key}.title`)"
          class="w-full rounded-control border border-line bg-raised px-3 py-2 font-mono text-xs text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none"
        />
      </UiPanel>
    </div>
    <p class="mt-3 text-xs text-ink-faint">{{ t('privacy.patterns') }}</p>
  </div>
</template>
