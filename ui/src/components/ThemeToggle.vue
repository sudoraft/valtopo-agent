<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useTheme } from '@/lib/theme'
import UiButton from './ui/Button.vue'
import IconMoon from '~icons/lucide/moon'
import IconSun from '~icons/lucide/sun'

// Light/dark switch.
const { t } = useI18n()
const { theme, toggle } = useTheme()
</script>

<template>
  <UiButton
    variant="ghost"
    icon-only
    :icon="theme === 'dark' ? IconSun : IconMoon"
    :label="theme === 'dark' ? t('header.themeLight') : t('header.themeDark')"
    @click="toggle"
  />
</template>
