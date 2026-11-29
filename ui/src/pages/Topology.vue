<script setup lang="ts">
import { useResizeObserver, useStorage } from '@vueuse/core'
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import HealthDot from '@/components/HealthDot.vue'
import NodeIcon from '@/components/NodeIcon.vue'
import PageHeader from '@/components/PageHeader.vue'
import TopologyDetail from '@/components/topology/TopologyDetail.vue'
import TopologyGroup from '@/components/topology/TopologyGroup.vue'
import NetworkView from '@/components/topology/NetworkView.vue'
import UiSegmented from '@/components/ui/Segmented.vue'
import IconCable from '~icons/lucide/cable'
import IconLayers from '~icons/lucide/layers'
import UiInput from '@/components/ui/Input.vue'
import UiMeter from '@/components/ui/Meter.vue'
import UiSwitch from '@/components/ui/Switch.vue'
import { percent } from '@/lib/format'
import { allNodes, matches, type Health, type LayerId } from '@/lib/model'
import { layers, machineHealth, snapshot } from '@/lib/state'
import IconBoxes from '~icons/lucide/boxes'
import IconDatabase from '~icons/lucide/database'
import IconNetwork from '~icons/lucide/network'
import IconPackage from '~icons/lucide/package'
import IconSearch from '~icons/lucide/search'

// The machine's topology: the host on top and its layers below (network, workloads, storage, software), drawn
// like the panel's 2D map. A trunk line ties every layer to the host; hovering or selecting an item draws its own
// connection to the host and dims the rest. Lines are computed from the elements' on-screen positions.
const { t, locale } = useI18n()

// Two views of the same machine: the connection map (who talks to what, live) and the layers (what is on it).
const view = useStorage<'connections' | 'layers'>('valtopo-agent-topology-view', 'connections')
const views = computed(() => [
  { value: 'connections' as const, label: t('topology.views.connections'), icon: IconCable },
  { value: 'layers' as const, label: t('topology.views.layers'), icon: IconLayers },
])

const query = ref('')
const problemsOnly = ref(false)
const selectedId = ref<string | null>(null)
const hoveredId = ref<string | null>(null)
const focusId = computed(() => hoveredId.value ?? selectedId.value)

const layerIcons: Record<LayerId, unknown> = { network: IconNetwork, workloads: IconBoxes, storage: IconDatabase, software: IconPackage }
const selectedNode = computed(() => allNodes(layers.value).find(node => node.id === selectedId.value) ?? null)
const matchCount = computed(() => allNodes(layers.value).filter(node => matches(node, query.value)).length)
const sample = computed(() => snapshot.value?.latest.sample)
const hostStatusDot: Record<Health, string> = { healthy: 'border-t-ok', warning: 'border-t-warn', critical: 'border-t-bad', offline: 'border-t-off', unknown: 'border-t-off' }

function onPointerOver(event: PointerEvent) {
  const element = (event.target as HTMLElement).closest<HTMLElement>('[data-node-id]')
  hoveredId.value = element?.dataset.nodeId ?? null
}

function select(id: string) {
  selectedId.value = selectedId.value === id ? null : id
}

// ── Connection lines ───────────────────────────────────────────────────────
const canvas = ref<HTMLElement | null>(null)
const size = reactive({ width: 0, height: 0 })
const trunk = ref<{ d: string, color: string }[]>([])
const focusPath = ref('')

interface Box { left: number, right: number, top: number, bottom: number }

function boxOf(selector: string): Box | null {
  const root = canvas.value
  const element = root?.querySelector<HTMLElement>(selector)
  if (!root || !element) return null
  const origin = root.getBoundingClientRect()
  const rect = element.getBoundingClientRect()
  return { left: rect.left - origin.left, right: rect.right - origin.left, top: rect.top - origin.top, bottom: rect.bottom - origin.top }
}

/** Recomputes the trunk (host → each layer) and the focus line (host → hovered item). */
function measure() {
  const root = canvas.value
  if (!root) return
  size.width = root.scrollWidth
  size.height = root.scrollHeight
  const host = boxOf('[data-node-id="host"]')
  if (!host) return
  const x = 14
  const startY = (host.top + host.bottom) / 2
  trunk.value = layers.value.flatMap((layer) => {
    const header = boxOf(`[data-layer-id="${layer.id}"]`)
    if (!header) return []
    const y = header.top + 22
    return [{ d: `M${host.left},${startY} H${x + 8} Q${x},${startY} ${x},${startY + 8} V${y - 8} Q${x},${y} ${x + 8},${y} H${header.left}`, color: layer.color }]
  })
  focusPath.value = ''
  const id = focusId.value
  if (id && id !== 'host') {
    const target = boxOf(`[data-node-id="${CSS.escape(id)}"]`)
    if (target) {
      const from = { x: (host.left + host.right) / 2, y: host.bottom }
      const to = { x: (target.left + target.right) / 2, y: target.top }
      const bend = Math.max((to.y - from.y) / 2, 40)
      focusPath.value = `M${from.x},${from.y} C${from.x},${from.y + bend} ${to.x},${to.y - bend} ${to.x},${to.y}`
    }
  }
}

useResizeObserver(canvas, () => measure())
watch([layers, focusId, query, problemsOnly, view], () => nextTick(measure))
onMounted(() => nextTick(measure))
</script>

<template>
  <div v-if="snapshot">
    <PageHeader :title="t('topology.title')" :description="t(view === 'connections' ? 'topology.connectionsDescription' : 'topology.description')">
      <UiSegmented v-model="view" :options="views" :label="t('topology.views.label')" />
    </PageHeader>

    <NetworkView v-if="view === 'connections'" />

    <template v-else>
    <div class="mb-4 flex flex-wrap items-center gap-3 rounded-panel border border-line bg-surface p-2.5 shadow-panel">
      <UiInput v-model="query" :icon="IconSearch" :placeholder="t('topology.search')" class="w-full sm:w-72" />
      <span v-if="query" class="text-xs text-ink-faint">{{ t('topology.matches', { count: matchCount }) }}</span>
      <UiSwitch v-model="problemsOnly" :label="t('topology.problemsOnly')" class="ml-auto" />
    </div>

    <div class="grid items-start gap-4 xl:grid-cols-[1fr_320px]">
      <div ref="canvas" class="relative pl-8" @pointerover="onPointerOver" @pointerleave="hoveredId = null">
        <!-- The machine -->
        <article
          data-node-id="host"
          class="mb-5 max-w-xl cursor-pointer rounded-panel border border-t-3 border-line bg-surface p-3 shadow-panel transition-colors hover:border-line-strong"
          :class="[hostStatusDot[machineHealth], selectedId === 'host' ? 'ring-2 ring-violet/60' : '']"
          role="button"
          tabindex="0"
          @click="selectedId = null"
          @keydown.enter="selectedId = null"
        >
          <div class="flex items-center gap-3">
            <NodeIcon kind="host" size="lg" />
            <div class="min-w-0 flex-1">
              <p class="flex items-center gap-2">
                <span class="truncate font-mono text-[15px] font-semibold text-ink">{{ snapshot.host?.hostname ?? snapshot.status.hostname }}</span>
                <HealthDot :health="machineHealth" />
              </p>
              <p class="truncate text-xs text-ink-faint">
                {{ snapshot.host ? `${snapshot.host.os} ${snapshot.host.osVersion} · ${snapshot.host.arch}` : snapshot.status.platform }}
              </p>
            </div>
          </div>
          <div class="mt-3 grid grid-cols-2 gap-3">
            <UiMeter :label="t('overview.cpu')" :value="sample?.cpu?.usage ?? 0" :display="percent(sample?.cpu?.usage, locale)" />
            <UiMeter :label="t('overview.memory')" :value="sample?.memory?.usedPct ?? 0" :display="percent(sample?.memory?.usedPct, locale)" />
          </div>
        </article>

        <!-- Layers around the machine -->
        <div class="flex flex-col gap-5">
          <section
            v-for="layer in layers"
            :key="layer.id"
            :data-layer-id="layer.id"
            class="layer rounded-stage border-2 p-3 sm:p-4"
            :style="{ '--layer-color': layer.color }"
          >
            <header class="mb-3 flex items-center gap-2.5">
              <span class="flex size-7 shrink-0 items-center justify-center rounded-control text-white" :style="{ background: layer.color }">
                <component :is="layerIcons[layer.id]" class="size-4" />
              </span>
              <span class="text-[15px] font-semibold text-ink">{{ t(`layer.${layer.id}`) }}</span>
              <span class="text-xs text-ink-faint">{{ t('topology.items', { count: layer.groups.reduce((sum, group) => sum + group.nodes.length, 0) }) }}</span>
            </header>
            <div class="flex flex-col gap-4">
              <TopologyGroup
                v-for="group in layer.groups"
                :key="group.id"
                :group="group"
                :query="query"
                :problems-only="problemsOnly"
                :selected-id="selectedId"
                :focus-id="focusId"
                @select="select"
              />
            </div>
          </section>
        </div>

        <svg class="pointer-events-none absolute top-0 left-0 z-10 overflow-visible" :width="size.width" :height="size.height" aria-hidden="true">
          <defs>
            <marker id="topology-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0,0 L10,5 L0,10 z" class="fill-violet" />
            </marker>
          </defs>
          <path v-for="line in trunk" :key="line.d" :d="line.d" fill="none" stroke-width="1.5" stroke-linecap="round" :style="{ stroke: line.color, opacity: focusPath ? 0.2 : 0.55 }" />
          <path v-if="focusPath" :d="focusPath" fill="none" stroke-width="2.25" stroke-linecap="round" class="stroke-violet" marker-end="url(#topology-arrow)" />
        </svg>
      </div>

      <TopologyDetail
        class="xl:sticky xl:top-28"
        :node="selectedNode"
        :snapshot="snapshot"
        :host-health="machineHealth"
        @close="selectedId = null"
      />
    </div>
    </template>
  </div>
</template>

<style scoped>
/* Layer frame: a light tint of the layer color with a translucent border, as on the panel's map. */
.layer {
  border-color: color-mix(in srgb, var(--layer-color) 45%, transparent);
  background: color-mix(in srgb, var(--layer-color) 6%, transparent);
}
</style>
