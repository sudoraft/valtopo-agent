<script setup lang="ts">
import { watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppHeader from './components/AppHeader.vue'
import { session, snapshot, snapshotError } from './lib/state'
import IconAlertTriangle from '~icons/lucide/alert-triangle'
import IconLoader from '~icons/lucide/loader-circle'

// Application shell: header and page for signed-in users, the bare sign-in page otherwise.
const { t } = useI18n()
const route = useRoute()
const router = useRouter()

// When the session expires (401 from any request) go back to the sign-in page.
watch(() => session.authenticated, (authenticated) => {
  if (!authenticated && route.path !== '/login') router.replace({ path: '/login', query: { redirect: route.fullPath } })
})
</script>

<template>
  <RouterView v-if="route.meta.public" />
  <div v-else class="min-h-screen">
    <AppHeader />
    <div v-if="snapshot?.status.revoked" class="border-b border-bad/30 bg-bad/10 px-6 py-2.5 text-center text-sm text-bad">
      {{ t('banner.revoked') }}
      <RouterLink to="/connection" class="ml-1 font-medium underline">{{ t('nav.connection') }}</RouterLink>
    </div>
    <main class="mx-auto max-w-[1440px] px-4 py-6 sm:px-6">
      <p v-if="snapshotError" class="mb-4 flex items-center gap-2 rounded-panel border border-warn/40 bg-warn/10 px-4 py-2.5 text-sm text-warn">
        <IconAlertTriangle class="size-4" />{{ t('banner.unreachable') }}
      </p>
      <RouterView v-if="snapshot || route.path === '/privacy' || route.path === '/preview' || route.path === '/logs' || route.path === '/maintenance'" />
      <div v-else class="flex items-center justify-center gap-2 py-24 text-sm text-ink-faint">
        <IconLoader class="size-4 animate-spin" />{{ t('common.loading') }}
      </div>
    </main>
  </div>
</template>
