<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { neighbours, type MapOwner, type MapRemote, type NetMap } from '@/lib/netmap'
import type { ListenerScope, PeerScope } from '@/lib/types'
import IconBox from '~icons/lucide/box'
import IconCpu from '~icons/lucide/cpu'
import IconGlobe from '~icons/lucide/globe'
import IconHelp from '~icons/lucide/circle-help'
import IconHouse from '~icons/lucide/house'
import IconRepeat from '~icons/lucide/repeat'
import IconServer from '~icons/lucide/server'

// The connection map, laid out like a page so it always fits: inbound clients on the left, the machine in the middle
// (programs and containers as cards, their listening ports as chips inside), outbound destinations on the right.
// Lines run behind the cards from clients to ports and from programs to destinations; hovering or selecting an item
// lights up everything linked to it. On narrow screens the columns stack and the lines are left out.
const props = defineProps<{ map: NetMap, hostname: string, ips: string[], selectedId: string | null, query: string, exposedOnly: boolean }>()
const emit = defineEmits<{ select: [id: string | null] }>()
const { t } = useI18n()

const LIMIT = 12
const showAll = ref({ clients: false, dests: false, others: false })
const hovered = ref<string | null>(null)
const focus = computed(() => hovered.value ?? props.selectedId)
const lit = computed(() => (focus.value ? neighbours(props.map, focus.value) : null))
const needle = computed(() => props.query.trim().toLowerCase())

const services = computed(() => (props.exposedOnly ? props.map.services.filter(owner => owner.exposed) : props.map.services))
const others = computed(() => (showAll.value.others ? props.map.others : props.map.others.slice(0, LIMIT * 2)))
const clients = computed(() => (showAll.value.clients ? props.map.clients : props.map.clients.slice(0, LIMIT)))
const dests = computed(() => (showAll.value.dests ? props.map.dests : props.map.dests.slice(0, LIMIT)))
const portOf = (id: string) => props.map.ports.find(port => port.id === id)!

/** Faded when something else is in focus or when it does not match the search. */
function faded(id: string, text: string) {
  if (lit.value && !lit.value.has(id)) return true
  return Boolean(needle.value) && !text.toLowerCase().includes(needle.value)
}
const ownerText = (owner: MapOwner) => `${owner.name} ${owner.container?.image ?? ''} ${owner.ports.map(id => portOf(id).port).join(' ')}`
const remoteText = (remote: MapRemote) => `${remote.ip} ${remote.port ?? ''}`

const scopeColor: Record<PeerScope, string> = { public: 'var(--warn)', private: 'var(--blue)', loopback: 'var(--ink-faint)' }
const exposure: Record<ListenerScope, string> = { all: 'var(--warn)', address: 'var(--blue)', loopback: 'var(--off)' }
const ownerIcon = { process: IconCpu, container: IconBox, unknown: IconHelp }
const ownerTone = { process: 'bg-blue/12 text-blue', container: 'bg-accent/12 text-accent-strong', unknown: 'bg-ink-faint/14 text-ink-faint' }
const ownerName = (owner: MapOwner) => (owner.kind === 'unknown' ? t('netmap.unknownProcess') : owner.name)
const ownerSub = (owner: MapOwner) => (owner.kind === 'container' ? owner.container?.image : owner.pids.length ? `PID ${owner.pids.slice(0, 3).join(', ')}` : t('netmap.processHidden'))
const remoteIcon = (scope: PeerScope) => (scope === 'public' ? IconGlobe : scope === 'loopback' ? IconRepeat : IconHouse)

// ── Pointer ─────────────────────────────────────────────────────────────────
function itemAt(event: Event) {
  return (event.target as Element).closest<HTMLElement>('[data-node]')?.dataset.node ?? null
}
function onClick(event: MouseEvent) {
  const id = itemAt(event)
  emit('select', id === props.selectedId ? null : id)
}

// ── Lines behind the cards ──────────────────────────────────────────────────
const root = ref<HTMLElement | null>(null)
const size = ref({ width: 0, height: 0 })
interface Line { id: string, d: string, color: string, width: number, from: string, to: string }
const lines = ref<Line[]>([])

function measure() {
  const element = root.value
  if (!element) return
  size.value = { width: element.offsetWidth, height: element.offsetHeight }
  // Lines only make sense when the three columns sit side by side.
  if (window.innerWidth < 1280) {
    lines.value = []
    return
  }
  const origin = element.getBoundingClientRect()
  const box = (id: string) => {
    const node = element.querySelector<HTMLElement>(`[data-node="${CSS.escape(id)}"]`)
    if (!node || node.offsetParent === null) return null
    const rect = node.getBoundingClientRect()
    return { left: rect.left - origin.left, right: rect.right - origin.left, y: rect.top - origin.top + rect.height / 2 }
  }
  const result: Line[] = []
  for (const edge of props.map.edges) {
    if (edge.kind === 'internal') continue
    const from = box(edge.from)
    const to = box(edge.to)
    if (!from || !to) continue
    const x1 = from.right
    const x2 = to.left
    const mid = x1 + Math.max((x2 - x1) / 2, 30)
    result.push({
      id: edge.id, from: edge.from, to: edge.to, color: scopeColor[edge.scope ?? 'private'],
      width: Math.min(1.25 + Math.log2(Math.max(edge.count, 1)) * 0.6, 4),
      d: `M${x1},${from.y} C${mid},${from.y} ${mid},${to.y} ${x2},${to.y}`,
    })
  }
  lines.value = result
}

function lineOpacity(line: Line) {
  if (!lit.value) return 0.45
  return lit.value.has(line.from) && lit.value.has(line.to) ? 0.95 : 0.06
}

useResizeObserver(root, () => measure())
watch([() => props.map, services, clients, dests, others], () => nextTick(measure))
onMounted(() => nextTick(measure))
</script>

<template>
  <div ref="root" class="relative" @pointerover="hovered = itemAt($event)" @pointerleave="hovered = null" @click="onClick">
    <svg class="pointer-events-none absolute inset-0 z-0 overflow-visible" :width="size.width" :height="size.height" aria-hidden="true">
      <path
        v-for="line in lines"
        :key="line.id"
        :d="line.d"
        fill="none"
        stroke-linecap="round"
        :stroke="line.color"
        :stroke-width="line.width"
        :opacity="lineOpacity(line)"
        class="transition-opacity duration-150"
      />
    </svg>

    <div class="relative z-10 grid items-start gap-4 xl:grid-cols-[210px_minmax(0,1fr)_230px] xl:gap-10">
      <!-- Inbound clients -->
      <section class="min-w-0" :aria-label="t('netmap.columns.clients')">
        <h3 class="mb-2 flex items-center justify-between text-[11px] font-semibold tracking-wider text-ink-faint uppercase">
          {{ t('netmap.columns.clients') }}<span class="font-mono">{{ map.clients.length }}</span>
        </h3>
        <p v-if="!map.clients.length" class="rounded-control border border-dashed border-line px-3 py-2.5 text-xs text-ink-faint">{{ t('netmap.noClients') }}</p>
        <ul class="grid gap-1.5 sm:grid-cols-2 xl:grid-cols-1">
          <li v-for="remote in clients" :key="remote.id">
            <button
              type="button"
              :data-node="remote.id"
              class="flex w-full items-center gap-2 rounded-control border bg-surface px-2.5 py-1.5 text-left shadow-panel transition-opacity duration-150"
              :class="[selectedId === remote.id ? 'border-accent ring-1 ring-accent' : 'border-line hover:border-line-strong', faded(remote.id, remoteText(remote)) ? 'opacity-30' : '']"
            >
              <component :is="remoteIcon(remote.scope)" class="size-3.5 shrink-0" :style="{ color: scopeColor[remote.scope] }" />
              <span class="min-w-0 flex-1 truncate font-mono text-xs text-ink">{{ remote.ip }}</span>
              <span class="shrink-0 font-mono text-[10.5px] text-ink-faint">×{{ remote.count }}</span>
            </button>
          </li>
        </ul>
        <button v-if="map.clients.length > LIMIT" type="button" class="mt-2 text-xs text-accent hover:underline" @click.stop="showAll.clients = !showAll.clients">
          {{ showAll.clients ? t('topology.showLess') : t('topology.showAll', { count: map.clients.length }) }}
        </button>
      </section>

      <!-- The machine -->
      <section class="min-w-0 rounded-stage border-2 border-violet/40 bg-violet/[0.035] p-3 sm:p-4">
        <header class="mb-3 flex items-center gap-3">
          <span class="flex size-8 shrink-0 items-center justify-center rounded-control bg-violet/14 text-violet"><IconServer class="size-4" /></span>
          <div class="min-w-0 flex-1">
            <p class="truncate font-mono text-sm font-semibold text-ink">{{ hostname }}</p>
            <p class="truncate font-mono text-[11px] text-ink-faint" :title="ips.join(', ')">{{ ips.slice(0, 3).join(' · ') }}<template v-if="ips.length > 3"> +{{ ips.length - 3 }}</template></p>
          </div>
        </header>

        <p v-if="!services.length" class="rounded-control border border-dashed border-line px-3 py-2.5 text-xs text-ink-faint">{{ t('netmap.noServices') }}</p>
        <div class="grid gap-2.5 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          <article
            v-for="owner in services"
            :key="owner.id"
            :data-node="owner.id"
            class="min-w-0 cursor-pointer rounded-panel border bg-surface p-2.5 shadow-panel transition-opacity duration-150"
            :class="[selectedId === owner.id ? 'border-accent ring-1 ring-accent' : 'border-line hover:border-line-strong', faded(owner.id, ownerText(owner)) ? 'opacity-30' : '']"
          >
            <div class="flex items-center gap-2.5">
              <span class="flex size-7 shrink-0 items-center justify-center rounded-control" :class="ownerTone[owner.kind]">
                <component :is="ownerIcon[owner.kind]" class="size-4" />
              </span>
              <div class="min-w-0 flex-1">
                <p class="truncate text-[13px] font-semibold text-ink" :title="ownerName(owner)">{{ ownerName(owner) }}</p>
                <p class="truncate text-[11px] text-ink-faint" :title="ownerSub(owner)">{{ ownerSub(owner) }}</p>
              </div>
              <span v-if="owner.outbound" class="shrink-0 font-mono text-[10.5px] text-ink-faint" :title="t('netmap.outboundCount', { count: owner.outbound })">↗{{ owner.outbound }}</span>
            </div>
            <div class="mt-2 flex flex-wrap gap-1">
              <button
                v-for="port in owner.ports.map(portOf)"
                :key="port.id"
                type="button"
                :data-node="port.id"
                class="inline-flex h-6 items-center gap-1.5 rounded-full border bg-raised px-2 font-mono text-[11px] text-ink"
                :class="selectedId === port.id ? 'ring-1 ring-accent' : ''"
                :style="{ borderColor: `color-mix(in srgb, ${exposure[port.scope]} 55%, transparent)` }"
                :title="`${port.addresses.join(', ')} · ${t(`netmap.exposure.${port.scope}`)}`"
              >
                <span class="size-1.5 rounded-full" :style="{ background: exposure[port.scope] }" />
                {{ port.port }}<span v-if="port.proto === 'udp'" class="-ml-1 text-ink-faint">/udp</span>
                <span v-if="port.inbound" class="text-warn" :title="t('netmap.facts.inbound')">←{{ port.inbound }}</span>
                <span v-if="port.internal" class="text-violet" :title="t('netmap.facts.internal')">↩{{ port.internal }}</span>
              </button>
            </div>
          </article>
        </div>

        <template v-if="map.others.length">
          <h4 class="mt-4 mb-2 text-[11px] font-semibold tracking-wider text-ink-faint uppercase">{{ t('netmap.others') }}</h4>
          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="owner in others"
              :key="owner.id"
              type="button"
              :data-node="owner.id"
              class="inline-flex h-7 max-w-full items-center gap-1.5 rounded-control border bg-surface px-2 text-xs transition-opacity duration-150"
              :class="[selectedId === owner.id ? 'border-accent ring-1 ring-accent' : 'border-line hover:border-line-strong', faded(owner.id, ownerText(owner)) ? 'opacity-30' : '']"
            >
              <component :is="ownerIcon[owner.kind]" class="size-3.5 shrink-0 text-ink-faint" />
              <span class="truncate text-ink">{{ ownerName(owner) }}</span>
              <span v-if="owner.outbound" class="font-mono text-[10.5px] text-ink-faint">↗{{ owner.outbound }}</span>
            </button>
            <button v-if="map.others.length > LIMIT * 2" type="button" class="h-7 px-1 text-xs text-accent hover:underline" @click.stop="showAll.others = !showAll.others">
              {{ showAll.others ? t('topology.showLess') : t('topology.showAll', { count: map.others.length }) }}
            </button>
          </div>
        </template>
      </section>

      <!-- Outbound destinations -->
      <section class="min-w-0" :aria-label="t('netmap.columns.dests')">
        <h3 class="mb-2 flex items-center justify-between text-[11px] font-semibold tracking-wider text-ink-faint uppercase">
          {{ t('netmap.columns.dests') }}<span class="font-mono">{{ map.dests.length }}</span>
        </h3>
        <p v-if="!map.dests.length" class="rounded-control border border-dashed border-line px-3 py-2.5 text-xs text-ink-faint">{{ t('netmap.noDests') }}</p>
        <ul class="grid gap-1.5 sm:grid-cols-2 xl:grid-cols-1">
          <li v-for="remote in dests" :key="remote.id">
            <button
              type="button"
              :data-node="remote.id"
              class="flex w-full items-center gap-2 rounded-control border bg-surface px-2.5 py-1.5 text-left shadow-panel transition-opacity duration-150"
              :class="[selectedId === remote.id ? 'border-accent ring-1 ring-accent' : 'border-line hover:border-line-strong', faded(remote.id, remoteText(remote)) ? 'opacity-30' : '']"
              :title="`${remote.ip}:${remote.port}`"
            >
              <component :is="remoteIcon(remote.scope)" class="size-3.5 shrink-0" :style="{ color: scopeColor[remote.scope] }" />
              <span class="min-w-0 flex-1 truncate font-mono text-xs text-ink">{{ remote.ip }}<span class="text-ink-faint">:{{ remote.port }}</span></span>
              <span class="shrink-0 font-mono text-[10.5px] text-ink-faint">×{{ remote.count }}</span>
            </button>
          </li>
        </ul>
        <button v-if="map.dests.length > LIMIT" type="button" class="mt-2 text-xs text-accent hover:underline" @click.stop="showAll.dests = !showAll.dests">
          {{ showAll.dests ? t('topology.showLess') : t('topology.showAll', { count: map.dests.length }) }}
        </button>
      </section>
    </div>
  </div>
</template>
