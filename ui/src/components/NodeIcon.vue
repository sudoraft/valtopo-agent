<script setup lang="ts">
import type { NodeKind } from '@/lib/model'
import IconBox from '~icons/lucide/box'
import IconCog from '~icons/lucide/cog'
import IconCpu from '~icons/lucide/cpu'
import IconHardDrive from '~icons/lucide/hard-drive'
import IconHeartPulse from '~icons/lucide/heart-pulse'
import IconNetwork from '~icons/lucide/network'
import IconPackage from '~icons/lucide/package'
import IconServer from '~icons/lucide/server'

// Icon of a topology node kind, in a tinted square like the panel's technology icons.
withDefaults(defineProps<{ kind: NodeKind, size?: 'sm' | 'md' | 'lg' }>(), { size: 'md' })

const icons = {
  host: IconServer, interface: IconNetwork, disk: IconHardDrive, smart: IconHeartPulse,
  container: IconBox, service: IconCog, process: IconCpu, packages: IconPackage,
}
const tones: Record<NodeKind, string> = {
  host: 'bg-violet/14 text-violet', interface: 'bg-blue/12 text-blue', disk: 'bg-warn/14 text-warn', smart: 'bg-warn/14 text-warn',
  container: 'bg-accent/12 text-accent-strong', service: 'bg-accent/12 text-accent-strong', process: 'bg-accent/12 text-accent-strong',
  packages: 'bg-ink-faint/14 text-ink-soft',
}
</script>

<template>
  <span
    class="flex shrink-0 items-center justify-center rounded-control"
    :class="[tones[kind], { sm: 'size-6', md: 'size-8', lg: 'size-10' }[size]]"
  >
    <component :is="icons[kind]" :class="{ sm: 'size-3.5', md: 'size-4', lg: 'size-5' }[size]" />
  </span>
</template>
