<script setup lang="ts">
import { useDocumentVisibility, useIntervalFn } from '@vueuse/core'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import PageHeader from '@/components/PageHeader.vue'
import UiButton from '@/components/ui/Button.vue'
import UiEmpty from '@/components/ui/Empty.vue'
import UiInput from '@/components/ui/Input.vue'
import UiSegmented from '@/components/ui/Segmented.vue'
import { api, errorKey } from '@/lib/api'
import { dateTime, relative } from '@/lib/format'
import type { AgentEvent, Severity } from '@/lib/types'
import IconBox from '~icons/lucide/box'
import IconCog from '~icons/lucide/cog'
import IconCpu from '~icons/lucide/cpu'
import IconDoorOpen from '~icons/lucide/door-open'
import IconHardDrive from '~icons/lucide/hard-drive'
import IconHistory from '~icons/lucide/history'
import IconMemory from '~icons/lucide/memory-stick'
import IconPower from '~icons/lucide/power'
import IconSearch from '~icons/lucide/search'

// The event log: what changed on this machine, newest first — containers starting and stopping, services failing,
// new listening ports, usage above the thresholds in config.yaml and failing disks. Events are
// kept for 30 days on this machine and are never sent.
const { t, locale } = useI18n()

type Filter = 'all' | 'problems' | 'critical'
const filter = ref<Filter>('all')
const query = ref('')
const items = ref<AgentEvent[]>([])
const counts = ref<Partial<Record<Severity, number>>>({})
const more = ref(false)
const loading = ref(false)
const error = ref('')

const severityParam = computed(() => ({ all: '', problems: 'warning,critical', critical: 'critical' }[filter.value]))

/** Loads the events; background marks the periodic refresh, which does not keep the session alive. */
let latestLoad = 0
async function load(append = false, background = false) {
  const sequence = ++latestLoad
  loading.value = true
  try {
    const before = append && items.value.length ? `&before=${items.value.at(-1)!.id}` : ''
    const path = `/api/events?limit=200&severity=${severityParam.value}${before}`
    type Page = { items: AgentEvent[], counts24h: Partial<Record<Severity, number>>, more: boolean }
    const data = await (background ? api.poll<Page>(path) : api.get<Page>(path))
    // The filter changed, or a newer request was sent, while this one was on its way.
    if (sequence !== latestLoad) return
    items.value = append ? [...items.value, ...data.items] : data.items
    counts.value = data.counts24h
    more.value = data.more
    error.value = ''
  }
  catch (err) {
    if (sequence === latestLoad) error.value = t(errorKey(err))
  }
  finally {
    if (sequence === latestLoad) loading.value = false
  }
}

watch(filter, () => load())
const visibility = useDocumentVisibility()
const { pause, resume } = useIntervalFn(() => { if (items.value.length <= 200) load(false, true) }, 15_000, { immediate: false })
watch(visibility, value => (value === 'visible' ? resume() : pause()))
onMounted(async () => {
  await load()
  resume()
})

const filters = computed(() => [
  { value: 'all' as const, label: t('events.filter.all') },
  { value: 'problems' as const, label: t('events.filter.problems'), count: (counts.value.warning ?? 0) + (counts.value.critical ?? 0) },
  { value: 'critical' as const, label: t('events.filter.critical'), count: counts.value.critical ?? 0 },
])

const visible = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  if (!needle) return items.value
  return items.value.filter(item => `${item.message} ${item.subject} ${item.kind}`.toLocaleLowerCase().includes(needle))
})

/** Events grouped by calendar day, for the day headings. */
const days = computed(() => {
  const groups: { day: string, items: AgentEvent[] }[] = []
  const format = new Intl.DateTimeFormat(locale.value, { weekday: 'long', day: 'numeric', month: 'long' })
  for (const item of visible.value) {
    const day = format.format(new Date(item.at))
    const last = groups.at(-1)
    if (last?.day === day) last.items.push(item)
    else groups.push({ day, items: [item] })
  }
  return groups
})

const icons: Record<string, unknown> = {
  container: IconBox, service: IconCog, cpu: IconCpu, memory: IconMemory, disk: IconHardDrive, smart: IconHardDrive,
  port: IconDoorOpen, agent: IconPower,
}
const iconOf = (kind: string) => icons[kind.split('.')[0]!] ?? IconHistory
const tones: Record<Severity, string> = { info: 'bg-ink-faint/14 text-ink-soft', warning: 'bg-warn/14 text-warn', critical: 'bg-bad/14 text-bad' }
const time = (value: string) => new Intl.DateTimeFormat(locale.value, { timeStyle: 'medium' }).format(new Date(value))
</script>

<template>
  <div>
    <PageHeader :title="t('events.title')" :description="t('events.description')" />

    <div class="mb-4 flex flex-wrap items-center gap-3 rounded-panel border border-line bg-surface p-2.5 shadow-panel">
      <UiSegmented v-model="filter" :options="filters" :label="t('events.filter.label')" />
      <UiInput v-model="query" :icon="IconSearch" :placeholder="t('events.search')" class="w-full sm:ml-auto sm:w-64" />
    </div>

    <p v-if="error" class="mb-4 rounded-control bg-bad/10 px-3 py-2 text-sm text-bad">{{ error }}</p>

    <div v-if="!loading && !visible.length" class="rounded-panel border border-line bg-surface shadow-panel">
      <UiEmpty :icon="IconHistory" :title="t('events.emptyTitle')" :description="t('events.emptyText')" />
    </div>

    <div v-else class="space-y-5">
      <section v-for="group in days" :key="group.day">
        <h2 class="mb-2 text-xs font-semibold tracking-wide text-ink-faint uppercase">{{ group.day }}</h2>
        <ol class="overflow-hidden rounded-panel border border-line bg-surface shadow-panel">
          <li v-for="item in group.items" :key="item.id" class="flex items-start gap-3 border-b border-line px-4 py-3 last:border-b-0">
            <span class="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-control" :class="tones[item.severity]">
              <component :is="iconOf(item.kind)" class="size-4" />
            </span>
            <div class="min-w-0 flex-1">
              <p class="text-sm text-ink">{{ item.message }}</p>
              <p class="mt-0.5 font-mono text-[11px] text-ink-faint">{{ item.kind }}</p>
            </div>
            <time class="shrink-0 text-right font-mono text-xs text-ink-faint" :datetime="item.at" :title="dateTime(item.at, locale)">
              {{ time(item.at) }}
              <span class="block text-[10.5px]">{{ relative(item.at, locale) }}</span>
            </time>
          </li>
        </ol>
      </section>
      <div v-if="more && !query" class="flex justify-center">
        <UiButton :loading="loading" @click="load(true)">{{ t('events.loadMore') }}</UiButton>
      </div>
    </div>
  </div>
</template>
