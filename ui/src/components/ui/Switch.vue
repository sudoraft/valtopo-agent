<script setup lang="ts">
import { useId } from 'vue'

// On/off switch with an optional label and description.
defineProps<{ label?: string, description?: string, disabled?: boolean }>()
const model = defineModel<boolean>({ default: false })
const id = useId()
</script>

<template>
  <div class="flex items-start justify-between gap-4">
    <label v-if="label" :for="id" class="min-w-0 cursor-pointer">
      <span class="block text-sm font-medium text-ink">{{ label }}</span>
      <span v-if="description" class="mt-0.5 block text-[13px] text-ink-faint">{{ description }}</span>
    </label>
    <button
      :id="id"
      type="button"
      role="switch"
      :aria-checked="model"
      :disabled="disabled"
      class="relative h-5.5 w-10 shrink-0 rounded-full border transition-colors disabled:opacity-45"
      :class="model ? 'border-accent bg-accent' : 'border-line bg-raised'"
      @click="model = !model"
    >
      <span
        class="block size-4 rounded-full transition-transform duration-150"
        :class="model ? 'translate-x-[19px] bg-accent-ink' : 'translate-x-0.5 bg-ink-soft'"
      />
    </button>
  </div>
</template>
