<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { MessageCircleQuestion, Trash2 } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { EmptyNote, IndexPage, PageState } from '@/components/layout'
import ConfirmDialog from '@/components/shell/ConfirmDialog.vue'
import { DeleteGrill, ListGrills } from '@/api/grill'
import type * as model from '@/types/model'
import { onEvent } from '@/lib/platform/events'
import CountUp from '@/components/motion/CountUp.vue'
import GlideList from '@/components/motion/GlideList.vue'
import { scaleIn } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import { useRefreshKey } from '@/composables/useRefreshKey'
import { errorMessage } from '@/lib/utils'
import { ROW_PAD, rowTone } from '@/lib/listRow'
import { formatDateTime } from '@/lib/time'

const emit = defineEmits<{ (e: 'open', id: string): void }>()

const grills = ref<model.GrillSummary[] | null>(null)
const loadError = ref('')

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
    loadError.value = ''
  } catch (err) {
    if (seq !== latest) return
    // A failed refresh keeps the list on screen.
    if (grills.value) toast.error('Could not refresh design grills: ' + errorMessage(err))
    else loadError.value = errorMessage(err)
  }
}

// Kept while the dialog fades out, so its text stays.
const deleting = ref<model.GrillSummary | null>(null)
const confirmOpen = ref(false)
function askRemove(g: model.GrillSummary): void {
  deleting.value = g
  confirmOpen.value = true
}

async function remove(): Promise<void> {
  const g = deleting.value
  if (!g) return
  await DeleteGrill(g.id)
  toast(`Deleted “${g.topic}”`)
}

const off = onEvent('grill:updated', () => void load())
useRefreshKey(load)
onMounted(load)
onUnmounted(off)
</script>

<template>
  <IndexPage title="Design grills" description="Settle a design with an agent before anyone builds it: answer its questions, then it writes the design doc.">
    <ul v-if="grills?.length" class="divide-y divide-border rounded-md border border-border">
      <GlideList v-slot="{ item: g }" :items="grills" :item-key="(g) => g.id">
        <li class="grid" :class="arriving && grills.indexOf(g) < 15 && 'wow-rise'" :style="arriving ? { '--i': grills.indexOf(g) } : undefined">
          <div class="min-h-0 min-w-0">
            <div class="group flex items-center gap-3 transition-colors duration-fast" :class="[ROW_PAD, rowTone()]">
              <button type="button" data-vim-item class="flex min-w-0 flex-1 items-center gap-3 text-left" @click="emit('open', g.id)">
                <MessageCircleQuestion class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-sm font-medium">{{ g.topic }}</span>
                  <span class="block truncate text-xs text-muted-foreground"><CountUp :value="g.answered" /> of <CountUp :value="g.questions" /> answered · {{ formatDateTime(g.updated_at) }}</span>
                </span>
                <Transition v-bind="scaleIn"><Badge v-if="g.status === 'finished'" variant="secondary">Finished</Badge></Transition>
              </button>
              <Button
                variant="ghost"
                size="icon-xs"
                class="text-muted-foreground opacity-0 group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100 hover:text-destructive"
                :aria-label="`Delete ${g.topic}`"
                title="Delete"
                @click="askRemove(g)"
              ><Trash2 class="size-3.5" /></Button>
            </div>
          </div>
        </li>
      </GlideList>
    </ul>

    <EmptyNote v-else-if="grills">
      <p>No design grills yet.</p>
      <p>
        Add gitura as an MCP server with the command <code class="rounded bg-muted px-1 font-mono text-xs">gitura mcp</code>,
        install the <code class="rounded bg-muted px-1 font-mono text-xs">gitura-design-grill</code> skill, then ask your agent to grill you about a design.
      </p>
    </EmptyNote>
    <PageState v-else-if="loadError" title="Could not load design grills" :error="loadError" @retry="load" />
    <ConfirmDialog v-model:open="confirmOpen" :title="`Delete “${deleting?.topic}”?`" confirm="Delete" :action="remove">
      This deletes its questions, your answers and the discussion. You can’t undo this.
    </ConfirmDialog>
  </IndexPage>
</template>
