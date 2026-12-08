<script setup lang="ts">
import { computed } from 'vue'
import { Terminal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { useRuns } from '@/composables/useRuns'

/** The title-strip toggle for a page's RunPanel, badged with the number of runs still going. */
const open = defineModel<boolean>('open', { required: true })

const { runs } = useRuns()
const pending = computed(() => runs.value.filter((r) => r.running).length)
</script>

<template>
  <Button
    variant="ghost"
    size="icon-xs"
    class="relative"
    :class="open ? 'text-foreground' : 'text-muted-foreground hover:text-foreground'"
    :aria-expanded="open"
    :aria-label="pending ? `Run history, ${pending} running` : 'Run history'"
    title="Run history"
    @click="open = !open"
  >
    <Terminal class="h-3.5 w-3.5" />
    <Transition enter-active-class="animate-in fade-in-0 zoom-in-50 animation-duration-fast" leave-active-class="animate-out fade-out-0 zoom-out-50 animation-duration-faster">
      <Badge v-if="pending" size="sm" class="pointer-events-none absolute -top-1 -right-1 min-w-4 px-1 tabular-nums">{{ pending }}</Badge>
    </Transition>
  </Button>
</template>
