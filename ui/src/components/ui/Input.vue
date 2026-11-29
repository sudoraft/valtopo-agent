<script setup lang="ts">
import { computed, useAttrs, useId, type Component } from 'vue'

// Text input with an optional leading icon, label and error text.
defineOptions({ inheritAttrs: false })

defineProps<{
  icon?: Component
  placeholder?: string
  type?: string
  label?: string
  error?: string
  disabled?: boolean
  /** Monospace value (addresses, URLs, expressions); the label keeps the normal font. */
  mono?: boolean
}>()

const model = defineModel<string>({ default: '' })
const id = useId()
const attrs = useAttrs()
const inputAttrs = computed(() => {
  const { class: _class, ...rest } = attrs
  return rest
})
</script>

<template>
  <div class="min-w-0" :class="$attrs.class">
    <label v-if="label" :for="id" class="mb-1.5 block text-[13px] font-medium text-ink-soft">{{ label }}</label>
    <div class="relative">
      <component :is="icon" v-if="icon" class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-ink-faint" />
      <input
        v-bind="inputAttrs"
        :id="id"
        v-model="model"
        :type="type ?? 'text'"
        :placeholder="placeholder"
        :disabled="disabled"
        :aria-invalid="Boolean(error)"
        :aria-describedby="error ? `${id}-error` : undefined"
        class="h-8.5 w-full rounded-control border bg-raised px-3 text-sm text-ink transition-colors placeholder:text-ink-faint hover:border-line-strong focus:border-accent focus:outline-none disabled:opacity-50"
        :class="[icon ? 'pl-8.5' : '', error ? 'border-bad' : 'border-line', mono ? 'font-mono' : '']"
      >
    </div>
    <p v-if="error" :id="`${id}-error`" class="mt-1.5 text-xs text-bad">{{ error }}</p>
  </div>
</template>
