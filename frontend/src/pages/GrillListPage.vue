<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { MessageCircleQuestion, Trash2 } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Events } from '@wailsio/runtime'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { DeleteGrill, ListGrills } from '@/bindings/gitura/internal/app/app'
import type * as model from '@/bindings/gitura/internal/model'
import CountUp from '@/components/motion/CountUp.vue'
import GlideList from '@/components/motion/GlideList.vue'
import { scaleIn } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import { errorMessage } from '@/lib/utils'

const emit = defineEmits<{ (e: 'open', id: string): void }>()

const grills = ref<model.GrillSummary[] | null>(null)

// Refreshes can overlap; only the latest one's answer counts, so an older list can't bring back a deleted grill.
let latest = 0
// The first list cascades in; rows that come and go later glide.
const arriving = ref(false)
async function load(): Promise<void> {
  const seq = ++latest
  try {
    const list = await ListGrills()
    if (seq !== latest) return
    if (!grills.value && list.length && !reducedMotion()) {
      arriving.value = true
      setTimeout(() => (arriving.value = false), 1400)
    }
    grills.value = list
  } catch (err) {
    if (seq !== latest) return
    grills.value ??= []
    toast.error('Could not load design grills: ' + errorMessage(err))
  }
}

async function remove(g: model.GrillSummary): Promise<void> {
  try {
    await DeleteGrill(g.id)
    toast(`Deleted “${g.topic}”`)
  } catch (err) {
    toast.error('Could not delete: ' + errorMessage(err))
  }
}

const when = (at: string) => new Date(at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

const off = Events.On('grill:updated', () => void load())
onMounted(load)
onUnmounted(off)
</script>

<template>
  <div data-vim-pane class="h-full overflow-y-auto">
    <div class="mx-auto flex max-w-3xl flex-col gap-4 p-6">
      <header>
        <h1 class="text-lg font-semibold">Design grills</h1>
        <p class="text-sm text-muted-foreground">Settle a design with an agent before anyone builds it: answer its questions, then it writes the design doc.</p>
      </header>

      <ul v-if="grills?.length" class="divide-y divide-border rounded-md border border-border">
        <GlideList v-slot="{ item: g }" :items="grills" :item-key="(g) => g.id">
          <li class="grid" :class="arriving && grills.indexOf(g) < 15 && 'wow-rise'" :style="arriving ? { '--i': grills.indexOf(g) } : undefined">
            <div class="min-h-0">
              <div class="group flex items-center gap-3 px-3 py-2.5">
                <button type="button" data-vim-item class="flex min-w-0 flex-1 items-center gap-3 text-left" @click="emit('open', g.id)">
                  <MessageCircleQuestion class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <span class="min-w-0 flex-1">
                    <span class="block truncate text-sm font-medium">{{ g.topic }}</span>
                    <span class="block truncate text-xs text-muted-foreground"><CountUp :value="g.answered" /> of <CountUp :value="g.questions" /> answered · {{ when(g.updated_at) }}</span>
                  </span>
                  <Transition v-bind="scaleIn"><Badge v-if="g.status === 'finished'" variant="secondary">Finished</Badge></Transition>
                </button>
                <Button
                  variant="ghost"
                  size="icon"
                  class="h-7 w-7 text-muted-foreground opacity-0 group-hover:opacity-100 focus-visible:opacity-100 hover:text-destructive"
                  :aria-label="`Delete ${g.topic}`"
                  title="Delete"
                  @click="remove(g)"
                ><Trash2 class="size-3.5" /></Button>
              </div>
            </div>
          </li>
        </GlideList>
      </ul>

      <div v-else-if="grills" class="animate-in fade-in-0 space-y-2 rounded-md border border-dashed border-border p-6 text-sm text-muted-foreground">
        <p>No design grills yet.</p>
        <p>
          Add gitura as an MCP server with the command <code class="rounded bg-muted px-1 font-mono text-xs">gitura mcp</code>,
          install the <code class="rounded bg-muted px-1 font-mono text-xs">gitura-design-grill</code> skill, then ask your agent to grill you about a design.
        </p>
      </div>
    </div>
  </div>
</template>
