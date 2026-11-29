<script setup lang="ts">
import { onKeyStroke, useStorage } from '@vueuse/core'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { allOwners, buildNetMap } from '@/lib/netmap'
import { snapshot } from '@/lib/state'
import UiButton from '../ui/Button.vue'
import UiEmpty from '../ui/Empty.vue'
import UiInput from '../ui/Input.vue'
import UiSwitch from '../ui/Switch.vue'
import ConnectionDetail from './ConnectionDetail.vue'
import ConnectionMap from './ConnectionMap.vue'
import IconCable from '~icons/lucide/cable'
import IconSearch from '~icons/lucide/search'

// The connection map view of the Topology page: a summary strip, filters, the map, and a drawer with the details of
// the selected item. Its data comes from the connections collector, which keeps everything on this machine.
const { t } = useI18n()
const query = ref('')
const selectedId = ref<string | null>(null)
const options = useStorage('valtopo-agent-netmap', { udp: false, loopback: false, exposedOnly: false }, undefined, { mergeDefaults: true })

const collector = computed(() => snapshot.value?.collectors.find(item => item.id === 'connections'))
const sockets = computed(() => snapshot.value?.latest.sockets)
const map = computed(() => (sockets.value && snapshot.value
  ? buildNetMap(sockets.value, snapshot.value.latest.sample.containers ?? [], snapshot.value.host, options.value)
  : null))
const hostname = computed(() => snapshot.value?.status.displayName || snapshot.value?.host?.hostname || snapshot.value?.status.hostname || '')
const placeholder = computed(() => {
  const item = collector.value
  if (!item || !item.enabled) return 'disabled'
  if (item.state === 'denied') return 'denied'
  if (item.state === 'unsupported') return 'unsupported'
  return 'collecting'
})

const stats = computed(() => {
  const value = map.value
  if (!value) return []
  const exposed = value.ports.filter(port => port.scope !== 'loopback').length
  return [
    { key: 'ports', value: value.ports.length, tone: '' },
    { key: 'exposed', value: exposed, tone: exposed ? 'text-warn' : '' },
    { key: 'programs', value: allOwners(value).length, tone: '' },
    { key: 'clients', value: value.clients.length, tone: '' },
    { key: 'dests', value: value.dests.length, tone: '' },
  ]
})

// A selection that disappears on refresh (a connection closed) closes the drawer.
watch(map, (value) => {
  if (!value || !selectedId.value) return
  const ids = new Set([...value.ports, ...allOwners(value), ...value.clients, ...value.dests].map(item => item.id))
  if (!ids.has(selectedId.value)) selectedId.value = null
})
onKeyStroke('Escape', () => { selectedId.value = null })
</script>

<template>
  <div>
    <div v-if="map" class="mb-3 grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-5">
      <div v-for="stat in stats" :key="stat.key" class="rounded-panel border border-line bg-surface px-3.5 py-2.5 shadow-panel">
        <p class="font-display text-xl font-semibold tabular-nums" :class="stat.tone || 'text-ink'">{{ stat.value }}</p>
        <p class="truncate text-xs text-ink-faint">{{ t(`netmap.stats.${stat.key}`) }}</p>
      </div>
    </div>

    <div class="mb-4 flex flex-wrap items-center gap-x-5 gap-y-3 rounded-panel border border-line bg-surface p-2.5 shadow-panel">
      <UiInput v-model="query" :icon="IconSearch" :placeholder="t('netmap.search')" class="w-full sm:w-64" />
      <div class="flex flex-wrap items-center gap-x-5 gap-y-2 sm:ml-auto">
        <UiSwitch v-model="options.exposedOnly" :label="t('netmap.exposedOnly')" />
        <UiSwitch v-model="options.udp" :label="t('netmap.showUdp')" />
        <UiSwitch v-model="options.loopback" :label="t('netmap.showLoopback')" />
      </div>
    </div>

    <template v-if="map">
      <div class="mb-4 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-[11.5px] text-ink-soft">
        <span class="flex items-center gap-1.5"><span class="size-2 rounded-full bg-warn" />{{ t('netmap.legend.exposed') }}</span>
        <span class="flex items-center gap-1.5"><span class="size-2 rounded-full bg-off" />{{ t('netmap.legend.localOnly') }}</span>
        <span class="flex items-center gap-1.5"><span class="font-mono text-warn">←</span>{{ t('netmap.facts.inbound') }}</span>
        <span class="flex items-center gap-1.5"><span class="font-mono text-violet">↩</span>{{ t('netmap.legend.internal') }}</span>
        <span class="flex items-center gap-1.5"><span class="h-0.5 w-4 rounded-full bg-warn" />{{ t('netmap.legend.public') }}</span>
        <span class="flex items-center gap-1.5"><span class="h-0.5 w-4 rounded-full bg-blue" />{{ t('netmap.legend.private') }}</span>
        <span class="text-ink-faint">· {{ t('netmap.howTo') }}</span>
      </div>
      <p v-if="sockets?.hidden" class="mb-4 rounded-control bg-warn/10 px-3 py-2 text-xs text-warn">{{ t('netmap.hiddenNote', { count: sockets.hidden }) }}</p>

      <ConnectionMap
        :map="map"
        :hostname="hostname"
        :ips="snapshot?.host?.ips ?? []"
        :selected-id="selectedId"
        :query="query"
        :exposed-only="options.exposedOnly"
        @select="selectedId = $event"
      />
    </template>
    <div v-else class="rounded-panel border border-line bg-surface shadow-panel">
      <UiEmpty :icon="IconCable" :title="t('netmap.emptyTitle')" :description="t(`topology.placeholder.${placeholder}`)">
        <UiButton v-if="placeholder !== 'collecting'" size="sm" to="/collectors">{{ t('topology.enableCollector') }}</UiButton>
      </UiEmpty>
    </div>

    <Transition
      enter-active-class="transition duration-200 ease-out-quint"
      enter-from-class="translate-x-full opacity-0"
      leave-active-class="transition duration-150 ease-in"
      leave-to-class="translate-x-full opacity-0"
    >
      <div v-if="map && selectedId" class="fixed inset-y-0 right-0 z-50 w-[min(380px,100vw)]">
        <ConnectionDetail :map="map" :selected-id="selectedId" @close="selectedId = null" />
      </div>
    </Transition>
  </div>
</template>
