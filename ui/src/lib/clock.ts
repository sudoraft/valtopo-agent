// One shared clock that ticks every second, for countdowns and "updated n s ago" texts.
import { useIntervalFn } from '@vueuse/core'
import { ref } from 'vue'

export const now = ref(new Date())
useIntervalFn(() => { now.value = new Date() }, 1000)
