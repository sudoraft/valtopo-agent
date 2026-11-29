// Light/dark theme, stored per browser. Dark is the default, like the Valtopo panel.
import { useStorage } from '@vueuse/core'
import { watchEffect } from 'vue'

const theme = useStorage<'dark' | 'light'>('valtopo-agent-theme', 'dark')

watchEffect(() => {
  document.documentElement.classList.toggle('dark', theme.value === 'dark')
})

export function useTheme() {
  return {
    theme,
    toggle: () => { theme.value = theme.value === 'dark' ? 'light' : 'dark' },
  }
}
