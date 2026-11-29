<script setup lang="ts">
import { onClickOutside } from '@vueuse/core'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { LANGUAGES, locale } from '@/lib/i18n'
import IconCheck from '~icons/lucide/check'
import FlagDe from '~icons/circle-flags/de'
import FlagEs from '~icons/circle-flags/es'
import FlagFr from '~icons/circle-flags/fr'
import FlagGb from '~icons/circle-flags/gb'
import FlagTr from '~icons/circle-flags/tr'

// Language menu with flags, like the panel's locale switcher.
const { t } = useI18n()
const open = ref(false)
const root = ref<HTMLElement | null>(null)
onClickOutside(root, () => { open.value = false })

const flags = { gb: FlagGb, tr: FlagTr, de: FlagDe, fr: FlagFr, es: FlagEs }
const current = () => LANGUAGES.find(language => language.code === locale.value) ?? LANGUAGES[0]

function choose(code: (typeof LANGUAGES)[number]['code']) {
  locale.value = code
  open.value = false
}
</script>

<template>
  <div ref="root" class="relative">
    <button
      type="button"
      class="inline-flex h-8.5 items-center gap-2 rounded-control px-2.5 text-ink-soft transition-colors hover:bg-raised hover:text-ink"
      :aria-label="t('header.language')"
      :aria-expanded="open"
      aria-haspopup="menu"
      @click="open = !open"
    >
      <component :is="flags[current().flag]" class="size-4" />
      <span class="font-mono text-xs uppercase">{{ locale }}</span>
    </button>
    <div v-if="open" role="menu" class="absolute right-0 z-50 mt-1.5 w-48 overflow-hidden rounded-panel border border-line bg-overlay p-1 shadow-float">
      <p class="px-2.5 pt-1.5 pb-1 text-[11px] font-medium tracking-wide text-ink-faint uppercase">{{ t('header.language') }}</p>
      <button
        v-for="language in LANGUAGES"
        :key="language.code"
        type="button"
        role="menuitemradio"
        :aria-checked="language.code === locale"
        class="flex w-full items-center gap-2.5 rounded-control px-2.5 py-1.5 text-left text-sm text-ink hover:bg-raised"
        @click="choose(language.code)"
      >
        <component :is="flags[language.flag]" class="size-4" />
        <span class="flex-1">{{ language.name }}</span>
        <span class="font-mono text-[11px] text-ink-faint uppercase">{{ language.code }}</span>
        <IconCheck v-if="language.code === locale" class="size-4 text-accent" />
      </button>
    </div>
  </div>
</template>
