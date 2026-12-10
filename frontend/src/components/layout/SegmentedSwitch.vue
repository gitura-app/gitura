<script setup lang="ts" generic="T extends string | number | boolean">
import { computed } from 'vue'

/** A two- or three-way switch for a PageToolbar (Button size xs, text-xs); a thumb slides to the chosen option. */
const props = defineProps<{ options: readonly { value: T; label: string }[] }>()
const model = defineModel<T>({ required: true })
defineSlots<{ default?(props: { option: { value: T; label: string } }): unknown }>()

const index = computed(() => Math.max(0, props.options.findIndex((o) => o.value === model.value)))
</script>

<template>
  <!-- Equal columns, so the thumb can slide between them with a transform alone. -->
  <div
    class="relative grid h-7 max-md:h-9 shrink-0 grid-cols-[repeat(var(--n),minmax(0,1fr))] whitespace-nowrap rounded-md bg-muted p-0.5 text-xs"
    :style="{ '--n': options.length, '--i': index }"
    role="group"
  >
    <span
      aria-hidden="true"
      class="absolute inset-y-0.5 left-0.5 w-[calc((100%-0.25rem)/var(--n))] translate-x-[calc(var(--i)*100%)] rounded bg-background shadow-sm transition-[translate] duration-fast ease-in-out"
    />
    <button
      v-for="o in options"
      :key="String(o.value)"
      type="button"
      class="relative rounded px-2 transition-colors duration-fast"
      :class="model === o.value ? 'text-foreground' : 'text-muted-foreground hover:text-foreground'"
      :aria-pressed="model === o.value"
      @click="model !== o.value && (model = o.value)"
    ><slot :option="o">{{ o.label }}</slot></button>
  </div>
</template>
