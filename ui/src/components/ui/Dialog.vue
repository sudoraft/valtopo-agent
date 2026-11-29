<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'

// Modal dialog built on <dialog>, which brings focus trapping and Escape handling.
const props = defineProps<{ open: boolean, title: string, description?: string }>()
const emit = defineEmits<{ close: [] }>()
const element = ref<HTMLDialogElement | null>(null)

watch(() => props.open, (open) => {
  if (open && !element.value?.open) element.value?.showModal()
  if (!open && element.value?.open) element.value.close()
}, { flush: 'post' })

onBeforeUnmount(() => element.value?.close())
</script>

<template>
  <dialog
    ref="element"
    class="m-auto w-[min(440px,calc(100vw-32px))] rounded-panel border border-line bg-surface p-0 text-ink shadow-float backdrop:bg-canvas/70 backdrop:backdrop-blur-sm"
    @close="emit('close')"
  >
    <div class="p-5">
      <h2 class="text-base font-semibold">{{ title }}</h2>
      <p v-if="description" class="mt-1.5 text-sm text-ink-soft">{{ description }}</p>
      <div class="mt-4">
        <slot />
      </div>
    </div>
    <footer v-if="$slots.footer" class="flex justify-end gap-2 border-t border-line px-5 py-3">
      <slot name="footer" />
    </footer>
  </dialog>
</template>
