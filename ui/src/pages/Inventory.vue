<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import HealthDot from '@/components/HealthDot.vue'
import NodeIcon from '@/components/NodeIcon.vue'
import PageHeader from '@/components/PageHeader.vue'
import StateBadge from '@/components/StateBadge.vue'
import UiBadge, { type Tone } from '@/components/ui/Badge.vue'
import UiButton from '@/components/ui/Button.vue'
import UiEmpty from '@/components/ui/Empty.vue'
import UiInput from '@/components/ui/Input.vue'
import UiMeter from '@/components/ui/Meter.vue'
import { api, errorKey } from '@/lib/api'
import { exportCSV, exportJSON } from '@/lib/export'
import { summary } from '@/lib/describe'
import { number } from '@/lib/format'
import { allNodes, matches, type Health, type MapNode, type NodeKind } from '@/lib/model'
import { layers, machineHealth, snapshot } from '@/lib/state'
import type { Disk, Package } from '@/lib/types'
import IconChevronRight from '~icons/lucide/chevron-right'
import IconDownload from '~icons/lucide/download'
import IconListTree from '~icons/lucide/list-tree'
import IconList from '~icons/lucide/list'
import IconSearch from '~icons/lucide/search'
import IconSearchX from '~icons/lucide/search-x'
import IconWaypoints from '~icons/lucide/waypoints'

// Inventory: everything on this machine as a table, like the panel's inventory. The hierarchy view nests items
// under the machine and their kind; the list view is flat. Packages are loaded on demand (there can be thousands).
const { t, locale } = useI18n()
const route = useRoute()

type KindFilter = NodeKind | 'package' | 'all'
const query = ref('')
const kind = ref<KindFilter>((route.query.kind as KindFilter) ?? 'all')
const health = ref<Health | 'all'>('all')
const view = ref<'tree' | 'list'>('tree')
const open = reactive<Record<string, boolean>>({ host: true })

const KINDS: NodeKind[] = ['interface', 'container', 'service', 'process', 'disk', 'smart']
const healthTones: Record<Health, Tone> = { healthy: 'ok', warning: 'warn', critical: 'bad', offline: 'neutral', unknown: 'neutral' }

// ── Packages (lazy) ─────────────────────────────────────────────────────────
const packages = ref<Package[] | null>(null)
const packageLimit = ref(200)
const error = ref('')
let packageRequest: Promise<void> | null = null
/** Loads the package list once; calls made while the request is open share it, and a failed one can be retried. */
function loadPackages() {
  if (packages.value) return Promise.resolve()
  packageRequest ??= api.get<{ manager: string, items: Package[] }>('/api/packages')
    .then((result) => {
      packages.value = result.items ?? []
      error.value = ''
    })
    .finally(() => { packageRequest = null })
  return packageRequest
}
function showError(err: unknown) {
  error.value = t(errorKey(err))
}
watch([() => open.package, kind, query], ([isOpen, current, text]) => {
  if (isOpen || current === 'package' || (text && text.length > 1)) loadPackages().catch(showError)
}, { immediate: true })
const packageRows = computed(() => (packages.value ?? []).filter(item => !query.value || `${item.name} ${item.version}`.toLocaleLowerCase().includes(query.value.toLocaleLowerCase())))

// ── Rows ────────────────────────────────────────────────────────────────────
const nodes = computed(() => allNodes(layers.value).filter(node => node.kind !== 'packages'))
const filtered = computed(() => nodes.value.filter(node =>
  (kind.value === 'all' || node.kind === kind.value)
  && (health.value === 'all' || node.health === health.value)
  && matches(node, query.value)))
const groups = computed(() => KINDS
  .map(id => ({ id, nodes: filtered.value.filter(node => node.kind === id), state: snapshot.value?.collectors.find(item => item.id === collectorOf(id)) }))
  .filter(group => group.nodes.length > 0 || (kind.value === 'all' && !query.value && health.value === 'all')))
const showPackages = computed(() => (kind.value === 'all' || kind.value === 'package') && health.value === 'all')
const packageTotal = computed(() => {
  if (!showPackages.value) return 0
  if (packages.value) return packageRows.value.length
  return query.value ? 0 : snapshot.value?.packages.count ?? 0
})
const total = computed(() => filtered.value.length + packageTotal.value)

function collectorOf(id: NodeKind) {
  return ({ interface: 'network', container: 'containers', service: 'services', process: 'processes', disk: 'disk', smart: 'diskHealth', host: 'host', packages: 'packages' } as const)[id]
}

function toggle(id: string) {
  open[id] = !open[id]
}

/** Downloads the whole inventory (filters are ignored: an export is a complete record). */
async function download(format: 'json' | 'csv') {
  try {
    await loadPackages()
  }
  catch (err) {
    return showError(err)
  }
  const hostname = snapshot.value?.host?.hostname ?? snapshot.value?.status.hostname ?? ''
  if (format === 'json') exportJSON(snapshot.value?.host ?? null, hostname, nodes.value, packages.value ?? [])
  else exportCSV(hostname, nodes.value, packages.value ?? [], node => summary(node, t, locale.value))
}

function value(node: MapNode): string {
  if (node.kind === 'container') return (node.record as { status: string }).status
  return ''
}
</script>

<template>
  <div v-if="snapshot">
    <PageHeader :title="t('inventory.title')" :description="t('inventory.description')">
      <UiButton :icon="IconDownload" @click="download('csv')">CSV</UiButton>
      <UiButton :icon="IconDownload" @click="download('json')">JSON</UiButton>
      <UiButton :icon="IconWaypoints" to="/topology">{{ t('inventory.showOnMap') }}</UiButton>
    </PageHeader>
    <p v-if="error" class="mb-4 rounded-control bg-bad/10 px-3 py-2 text-sm text-bad" role="alert">{{ error }}</p>

    <section class="rounded-panel border border-line bg-surface shadow-panel">
      <div class="flex flex-wrap items-center gap-2 border-b border-line p-3">
        <div class="flex rounded-control border border-line bg-raised p-0.5">
          <button
            v-for="option in ([['tree', IconListTree], ['list', IconList]] as const)"
            :key="option[0]"
            type="button"
            class="flex h-7 items-center gap-1.5 rounded-[5px] px-2.5 text-[13px] font-medium"
            :class="view === option[0] ? 'bg-surface text-ink shadow-panel' : 'text-ink-faint hover:text-ink-soft'"
            @click="view = option[0]"
          >
            <component :is="option[1]" class="size-4" />{{ t(`inventory.view.${option[0]}`) }}
          </button>
        </div>
        <UiInput v-model="query" :icon="IconSearch" :placeholder="t('inventory.search')" class="min-w-56 flex-1 sm:max-w-sm" />
        <select v-model="kind" class="h-8.5 rounded-control border border-line bg-raised px-2.5 text-sm text-ink" :aria-label="t('inventory.kind')">
          <option value="all">{{ t('inventory.allKinds') }}</option>
          <option v-for="item in KINDS" :key="item" :value="item">{{ t(`kind.${item}`) }}</option>
          <option value="package">{{ t('kind.package') }}</option>
        </select>
        <select v-model="health" class="h-8.5 rounded-control border border-line bg-raised px-2.5 text-sm text-ink" :aria-label="t('inventory.health')">
          <option value="all">{{ t('inventory.allHealth') }}</option>
          <option v-for="item in (['healthy', 'warning', 'critical', 'offline'] as const)" :key="item" :value="item">{{ t(`health.${item}`) }}</option>
        </select>
        <span class="ml-auto text-xs text-ink-faint">{{ t('inventory.count', { count: number(total, locale) }) }}</span>
      </div>

      <div class="overflow-x-auto">
        <table class="w-full min-w-[720px] text-sm">
          <thead>
            <tr class="border-b border-line text-left text-xs text-ink-faint">
              <th class="px-4 py-2.5 font-medium">{{ t('inventory.columns.name') }}</th>
              <th class="px-4 py-2.5 font-medium">{{ t('inventory.columns.status') }}</th>
              <th class="px-4 py-2.5 font-medium">{{ t('inventory.columns.detail') }}</th>
              <th class="px-4 py-2.5 font-medium">{{ t('inventory.columns.value') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-line">
            <!-- Hierarchy: the machine, then one row per kind, then the items -->
            <template v-if="view === 'tree'">
              <tr class="bg-raised/40">
                <td class="px-4 py-2.5" colspan="4">
                  <button type="button" class="flex items-center gap-2.5" @click="toggle('host')">
                    <IconChevronRight class="size-4 text-ink-faint transition-transform" :class="open.host ? 'rotate-90' : ''" />
                    <NodeIcon kind="host" size="sm" />
                    <span class="font-mono font-semibold text-ink">{{ snapshot.host?.hostname ?? snapshot.status.hostname }}</span>
                    <HealthDot :health="machineHealth" />
                    <span class="text-xs text-ink-faint">{{ snapshot.host ? `${snapshot.host.os} ${snapshot.host.osVersion}` : '' }}</span>
                  </button>
                </td>
              </tr>
              <template v-if="open.host">
                <template v-for="group in groups" :key="group.id">
                  <tr>
                    <td class="py-2 pr-4 pl-10" colspan="4">
                      <button type="button" class="flex items-center gap-2" @click="toggle(group.id)">
                        <IconChevronRight class="size-4 text-ink-faint transition-transform" :class="open[group.id] !== false ? 'rotate-90' : ''" />
                        <span class="font-medium text-ink-soft">{{ t(`kind.${group.id}`) }}</span>
                        <span class="rounded-full bg-ink-faint/14 px-1.5 font-mono text-[11px] text-ink-soft">{{ group.nodes.length }}</span>
                        <StateBadge v-if="group.state && group.state.state !== 'ok'" :state="group.state.enabled ? group.state.state : 'disabled'" />
                      </button>
                    </td>
                  </tr>
                  <template v-if="open[group.id] !== false">
                    <tr v-for="node in group.nodes" :key="node.id" class="hover:bg-raised/50">
                      <td class="py-2 pr-4 pl-16">
                        <span class="flex items-center gap-2.5">
                          <NodeIcon :kind="node.kind" size="sm" />
                          <span class="truncate font-mono text-[13px] text-ink">{{ node.name }}</span>
                        </span>
                      </td>
                      <td class="px-4 py-2"><UiBadge :tone="healthTones[node.health]" dot>{{ t(`health.${node.health}`) }}</UiBadge></td>
                      <td class="max-w-80 truncate px-4 py-2 text-[13px] text-ink-soft">{{ summary(node, t, locale) }}</td>
                      <td class="px-4 py-2 text-[13px] text-ink-faint">
                        <UiMeter v-if="node.kind === 'disk'" :value="(node.record as Disk).usedPct" class="w-32" />
                        <template v-else>{{ value(node) }}</template>
                      </td>
                    </tr>
                  </template>
                </template>

                <tr v-if="showPackages">
                  <td class="py-2 pr-4 pl-10" colspan="4">
                    <button type="button" class="flex items-center gap-2" @click="toggle('package')">
                      <IconChevronRight class="size-4 text-ink-faint transition-transform" :class="open.package ? 'rotate-90' : ''" />
                      <span class="font-medium text-ink-soft">{{ t('kind.package') }}</span>
                      <span class="rounded-full bg-ink-faint/14 px-1.5 font-mono text-[11px] text-ink-soft">{{ packageTotal }}</span>
                      <span class="font-mono text-xs text-ink-faint">{{ snapshot.packages.manager }}</span>
                    </button>
                  </td>
                </tr>
                <template v-if="showPackages && (open.package || kind === 'package' || query)">
                  <tr v-for="item in packageRows.slice(0, packageLimit)" :key="item.name" class="hover:bg-raised/50">
                    <td class="py-1.5 pr-4 pl-16">
                      <span class="flex items-center gap-2.5"><NodeIcon kind="packages" size="sm" /><span class="truncate font-mono text-[13px] text-ink">{{ item.name }}</span></span>
                    </td>
                    <td class="px-4 py-1.5"><UiBadge tone="ok" dot>{{ t('inventory.installed') }}</UiBadge></td>
                    <td class="px-4 py-1.5 font-mono text-[13px] text-ink-soft">{{ item.version || '—' }}</td>
                    <td class="px-4 py-1.5 font-mono text-xs text-ink-faint">{{ snapshot.packages.manager }}</td>
                  </tr>
                  <tr v-if="packageRows.length > packageLimit">
                    <td class="py-2 pl-16" colspan="4">
                      <UiButton size="sm" variant="ghost" @click="packageLimit += 500">{{ t('inventory.showMore', { count: packageRows.length - packageLimit }) }}</UiButton>
                    </td>
                  </tr>
                </template>
              </template>
            </template>

            <!-- Flat list -->
            <template v-else>
              <tr v-for="node in filtered" :key="node.id" class="hover:bg-raised/50">
                <td class="px-4 py-2">
                  <span class="flex items-center gap-2.5">
                    <NodeIcon :kind="node.kind" size="sm" />
                    <span class="min-w-0">
                      <span class="block truncate font-mono text-[13px] text-ink">{{ node.name }}</span>
                      <span class="block text-xs text-ink-faint">{{ t(`kind.${node.kind}`) }}</span>
                    </span>
                  </span>
                </td>
                <td class="px-4 py-2"><UiBadge :tone="healthTones[node.health]" dot>{{ t(`health.${node.health}`) }}</UiBadge></td>
                <td class="max-w-80 truncate px-4 py-2 text-[13px] text-ink-soft">{{ summary(node, t, locale) }}</td>
                <td class="px-4 py-2 text-[13px] text-ink-faint">
                  <UiMeter v-if="node.kind === 'disk'" :value="(node.record as Disk).usedPct" class="w-32" />
                  <template v-else>{{ value(node) }}</template>
                </td>
              </tr>
              <template v-if="showPackages">
                <tr v-for="item in packageRows.slice(0, packageLimit)" :key="item.name" class="hover:bg-raised/50">
                  <td class="px-4 py-1.5">
                    <span class="flex items-center gap-2.5"><NodeIcon kind="packages" size="sm" /><span class="truncate font-mono text-[13px] text-ink">{{ item.name }}</span></span>
                  </td>
                  <td class="px-4 py-1.5"><UiBadge tone="ok" dot>{{ t('inventory.installed') }}</UiBadge></td>
                  <td class="px-4 py-1.5 font-mono text-[13px] text-ink-soft">{{ item.version || '—' }}</td>
                  <td class="px-4 py-1.5 font-mono text-xs text-ink-faint">{{ snapshot.packages.manager }}</td>
                </tr>
                <tr v-if="packageRows.length > packageLimit">
                  <td class="px-4 py-2" colspan="4">
                    <UiButton size="sm" variant="ghost" @click="packageLimit += 500">{{ t('inventory.showMore', { count: packageRows.length - packageLimit }) }}</UiButton>
                  </td>
                </tr>
              </template>
            </template>
          </tbody>
        </table>
      </div>

      <UiEmpty v-if="total === 0" :icon="IconSearchX" :title="t('inventory.emptyTitle')" :description="t('inventory.emptyDescription')" class="m-4" />
    </section>
  </div>
</template>
