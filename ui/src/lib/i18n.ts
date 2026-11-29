// Interface language: five languages like the Valtopo panel. The choice is stored per browser; the first visit
// follows the browser language. Server-side texts are requested in the same language through the X-Lang header.
import { useStorage } from '@vueuse/core'
import { watch } from 'vue'
import { createI18n } from 'vue-i18n'
import { setLanguage } from './api'
import de from '../locales/de.json'
import en from '../locales/en.json'
import es from '../locales/es.json'
import fr from '../locales/fr.json'
import tr from '../locales/tr.json'

export const LANGUAGES = [
  { code: 'en', name: 'English', flag: 'gb' },
  { code: 'tr', name: 'Türkçe', flag: 'tr' },
  { code: 'de', name: 'Deutsch', flag: 'de' },
  { code: 'fr', name: 'Français', flag: 'fr' },
  { code: 'es', name: 'Español', flag: 'es' },
] as const

export type LanguageCode = (typeof LANGUAGES)[number]['code']

function browserLanguage(): LanguageCode {
  for (const candidate of navigator.languages ?? [navigator.language]) {
    const code = candidate.slice(0, 2).toLowerCase()
    if (LANGUAGES.some(language => language.code === code)) return code as LanguageCode
  }
  return 'en'
}

export const locale = useStorage<LanguageCode>('valtopo-agent-locale', browserLanguage())
// The stored value ends up in a request header; anything that is not one of the five languages is dropped.
if (!LANGUAGES.some(language => language.code === locale.value)) locale.value = browserLanguage()

export const i18n = createI18n({
  legacy: false,
  locale: locale.value,
  fallbackLocale: 'en',
  messages: { en, tr, de, fr, es },
})

watch(locale, (code) => {
  i18n.global.locale.value = code
  document.documentElement.lang = code
  setLanguage(code)
}, { immediate: true })
