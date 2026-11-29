<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { matches, type MapNode, type NodeGroup } from '@/lib/model'
import StateBadge from '../StateBadge.vue'
import TopologyTile from './TopologyTile.vue'
import IconChevronDown from '~icons/lucide/chevron-down'

// A collector's items inside a layer. When the collector produced nothing (disabled, permission denied, not
// supported, still collecting) a dashed placeholder explains why and links to the Collectors page.
const props = defineProps<{ group: NodeGroup, query: string, problemsOnly: boolean, selectedId: string | null, focusId: string | null }>()
const emit = defineEmits<{ select: [id: string] }>()
const { t } = useI18n()

/** Large groups (hundreds of services) start collapsed to the first tiles; problems are sorted first anyway. */
const COLLAPSED = 24
const expanded = ref(false)

const visible = computed(() => props.group.nodes.filter(node => !props.problemsOnly || node.health === 'critical' || node.health === 'warning'))
const shown = computed(() => (expanded.value ? visible.value : visible.value.slice(0, COLLAPSED)))
const state = computed(() => props.group.state)
const placeholder = computed(() => {
  if (props.group.nodes.length > 0) return null
  const current = state.value
  if (!current || current.state === '') return 'collecting'
  if (!current.enabled || current.state === 'disabled') return 'disabled'
  if (current.state === 'denied') return 'denied'
  if (current.state === 'unsupported') return 'unsupported'
  return 'empty'
})

function dimmed(node: MapNode): boolean {
  if (!matches(node, props.query)) return true
  return props.focusId !== null && props.focusId !== node.id && props.focusId !== 'host'
}
</script>

<template>
  <div>
    <div class="mb-2 flex items-center gap-2">
      <h3 class="text-[13px] font-semibold text-ink-soft">{{ t(`kind.${group.id}`) }}</h3>
      <span class="rounded-full bg-ink-faint/14 px-1.5 font-mono text-[11px] text-ink-soft">{{ group.nodes.length }}</span>
      <StateBadge v-if="state && state.state !== 'ok'" :state="state.enabled ? state.state : 'disabled'" />
    </div>

    <div v-if="placeholder" class="rounded-panel border border-dashed border-line px-3 py-3 text-[13px] text-ink-faint">
      <p>{{ t(`topology.placeholder.${placeholder}`) }}</p>
      <p v-if="state?.reason && placeholder !== 'disabled'" class="mt-1 font-mono text-xs">{{ state.reason }}</p>
      <RouterLink v-if="placeholder === 'disabled' || placeholder === 'denied'" to="/collectors" class="mt-1.5 inline-block text-xs font-medium text-accent hover:underline">
        {{ t(placeholder === 'denied' ? 'topology.howToGrant' : 'topology.enableCollector') }}
      </RouterLink>
    </div>
    <p v-else-if="visible.length === 0" class="text-[13px] text-ink-faint">{{ t('topology.noProblems') }}</p>
    <div v-else class="flex flex-wrap items-start gap-2">
      <TopologyTile
        v-for="node in shown"
        :key="node.id"
        :node="node"
        :selected="node.id === selectedId"
        :dimmed="dimmed(node)"
        @select="emit('select', $event)"
      />
      <button
        v-if="visible.length > COLLAPSED"
        type="button"
        class="flex h-[58px] w-40 items-center justify-center gap-1.5 rounded-control border border-dashed border-line text-[13px] text-ink-soft hover:border-line-strong hover:text-ink"
        @click="expanded = !expanded"
      >
        <IconChevronDown class="size-4 transition-transform" :class="expanded ? 'rotate-180' : ''" />
        {{ expanded ? t('topology.showLess') : t('topology.showAll', { count: visible.length }) }}
      </button>
    </div>
  </div>
</template>
