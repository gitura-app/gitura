<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Minus, Square, X } from '@lucide/vue'
import { wails } from '@/lib/platform/desktop'
import { desktop } from '@/lib/platform/desktop'
import { serverBuild } from '@/lib/platform/serverBuild'

defineProps<{ vertical?: boolean }>()

const icon = 'transition-transform duration-slow ease-spring group-active:scale-75'

// Empty until the window manager answers, so buttons it hides never flash in; always empty in a server build's tab.
const buttons = ref<string[]>([])
onMounted(async () => {
  if (serverBuild()) return
  buttons.value = await (await desktop()).WindowButtons().catch(() => ['minimize', 'maximize', 'close'])
})
</script>

<template>
  <div
    v-if="buttons.length"
    class="flex shrink-0 self-stretch animate-in fade-in-0"
    :class="vertical ? 'flex-col items-center gap-1 py-2' : 'items-stretch'"
    style="--wails-draggable: no-drag"
  >
    <button
      v-if="buttons.includes('minimize')"
      class="group grid place-items-center text-muted-foreground hover:bg-accent hover:text-foreground"
      :class="vertical ? 'h-7 w-7 rounded-md' : 'w-11'"
      aria-label="Minimise window"
      @click="wails().then((w) => w.Window.Minimise())"
    >
      <Minus :class="[icon, 'h-3.5 w-3.5 group-hover:translate-y-1']" />
    </button>
    <button
      v-if="buttons.includes('maximize')"
      class="group grid place-items-center text-muted-foreground hover:bg-accent hover:text-foreground"
      :class="vertical ? 'h-7 w-7 rounded-md' : 'w-11'"
      aria-label="Maximise or restore window"
      @click="wails().then((w) => w.Window.ToggleMaximise())"
    >
      <Square :class="[icon, 'h-3 w-3 group-hover:scale-125']" />
    </button>
    <button
      v-if="buttons.includes('close')"
      class="group grid place-items-center text-muted-foreground hover:bg-red-600 hover:text-white"
      :class="vertical ? 'h-7 w-7 rounded-md' : 'w-11'"
      aria-label="Close window"
      @click="wails().then((w) => w.Application.Quit())"
    >
      <X :class="[icon, 'h-3.5 w-3.5 group-hover:rotate-90']" />
    </button>
  </div>
</template>
