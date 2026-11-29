<script setup lang="ts">
import { computed, type Component } from 'vue'
import IconLoader from '~icons/lucide/loader-circle'

// Basic button. With "to" it renders a router link.
interface Props {
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger'
  size?: 'sm' | 'md' | 'lg'
  icon?: Component
  /** Square icon-only button; "label" is then required for accessibility. */
  iconOnly?: boolean
  label?: string
  loading?: boolean
  disabled?: boolean
  to?: string
  type?: 'button' | 'submit'
}

const props = withDefaults(defineProps<Props>(), { variant: 'secondary', size: 'md', type: 'button' })

const variantClasses: Record<NonNullable<Props['variant']>, string> = {
  primary: 'bg-accent text-accent-ink font-semibold hover:bg-accent-strong',
  secondary: 'bg-raised text-ink border border-line hover:border-line-strong hover:bg-overlay',
  ghost: 'text-ink-soft hover:text-ink hover:bg-raised',
  danger: 'bg-bad/12 text-bad border border-bad/30 hover:bg-bad/20',
}

const sizeClasses = computed(() => {
  if (props.iconOnly) return { sm: 'size-7', md: 'size-8.5', lg: 'size-11' }[props.size]
  return { sm: 'h-7 px-2.5 text-[13px] gap-1.5', md: 'h-8.5 px-3.5 text-sm gap-2', lg: 'h-11 px-5 text-[15px] gap-2.5' }[props.size]
})
</script>

<template>
  <component
    :is="to ? 'RouterLink' : 'button'"
    :to="to"
    :type="to ? undefined : type"
    :disabled="to ? undefined : disabled || loading"
    :aria-label="iconOnly ? label : undefined"
    :title="iconOnly ? label : undefined"
    class="inline-flex shrink-0 items-center justify-center rounded-control font-medium whitespace-nowrap transition-colors duration-150 select-none active:translate-y-px disabled:pointer-events-none disabled:opacity-45"
    :class="[variantClasses[variant], sizeClasses]"
  >
    <IconLoader v-if="loading" class="size-4 animate-spin" />
    <component :is="icon" v-else-if="icon" class="size-4 shrink-0" />
    <slot v-if="!iconOnly">{{ label }}</slot>
  </component>
</template>
