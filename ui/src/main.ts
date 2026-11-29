// Entry point of the agent's local web UI.
import { createApp } from 'vue'
import App from './App.vue'
import './assets/main.css'
import { i18n } from './lib/i18n'
import { loadSession } from './lib/state'
import './lib/theme'
import { router } from './router'

async function start() {
  await loadSession().catch(() => {})
  createApp(App).use(i18n).use(router).mount('#app')
}

start()
