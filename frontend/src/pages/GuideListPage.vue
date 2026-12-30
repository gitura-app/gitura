<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Bot, Route, Trash2 } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { EmptyNote, IndexPage, PageState } from '@/components/layout'
import ConfirmDialog from '@/components/shell/ConfirmDialog.vue'
import { DeleteGuide, ListGuides } from '@/api/guide'
import type * as model from '@/types/model'
import { onEvent } from '@/lib/platform/events'
import CountUp from '@/components/motion/CountUp.vue'
import GlideList from '@/components/motion/GlideList.vue'
import { scaleIn } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import { useRefreshKey } from '@/composables/useRefreshKey'
import { errorMessage } from '@/lib/utils'
import { forgetGuide } from '@/lib/agents/guide'
import { ROW_PAD, rowTone } from '@/lib/listRow'
import { formatDateTime } from '@/lib/time'

const emit = defineEmits<{ (e: 'open', id: string): void }>()

const guides = ref<model.GuideReviewSummary[] | null>(null)
const loadError = ref('')

// Refreshes can overlap; only the latest one's answer counts, so an older list can't bring back a deleted review.
let latest = 0
// The first list cascades in; rows that come and go later glide.
const arriving = ref(false)
async function load(): Promise<void> {
  const seq = ++latest
  try {
    const list = await ListGuides()
    if (seq !== latest) return
    if (!guides.value && list.length && !reducedMotion()) {
      arriving.value = true
      setTimeout(() => (arriving.value = false), 1400)
    }
    guides.value = list
    loadError.value = ''
  } catch (err) {
    if (seq !== latest) return
    // A failed refresh keeps the list on screen.
    if (guides.value) toast.error('Could not refresh guided reviews: ' + errorMessage(err))
    else loadError.value = errorMessage(err)
  }
}

// Kept while the dialog fades out, so its text stays.
const deleting = ref<model.GuideReviewSummary | null>(null)
const confirmOpen = ref(false)
function askRemove(g: model.GuideReviewSummary): void {
  deleting.value = g
  confirmOpen.value = true
}

async function remove(): Promise<void> {
  const g = deleting.value
  if (!g) return
  await DeleteGuide(g.id)
  forgetGuide(g.id)
  toast(`Deleted “${g.title}”`)
}

const off = onEvent('guide:updated', () => void load())
useRefreshKey(load)
onMounted(load)
onUnmounted(off)
</script>

<template>
  <IndexPage title="Guided reviews" description="Step through PRs and local changes in the order an agent or a shared tour sets.">
    <ul v-if="guides?.length" class="divide-y divide-border rounded-md border border-border">
      <GlideList v-slot="{ item: g }" :items="guides" :item-key="(g) => g.id">
        <li class="grid" :class="arriving && guides.indexOf(g) < 15 && 'wow-rise'" :style="arriving ? { '--i': guides.indexOf(g) } : undefined">
          <div class="min-h-0 min-w-0">
            <div class="group flex items-center gap-3 transition-colors duration-fast" :class="[ROW_PAD, rowTone()]">
              <button type="button" data-vim-item class="flex min-w-0 flex-1 items-center gap-3 text-left" @click="emit('open', g.id)">
                <Route class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-sm font-medium">{{ g.title }}</span>
                  <span class="block text-xs text-muted-foreground"><CountUp :value="g.decided" /> of <CountUp :value="g.stops" /> stops reviewed · {{ formatDateTime(g.updated_at) }}</span>
                </span>
                <Badge v-if="g.agent" variant="outline" class="gap-1"><Bot />Agent</Badge>
                <Transition v-bind="scaleIn"><Badge v-if="g.status === 'finished'" variant="secondary">Finished</Badge></Transition>
              </button>
              <Button
                variant="ghost"
                size="icon-xs"
                class="text-muted-foreground opacity-0 group-hover:opacity-100 focus-visible:opacity-100 max-md:opacity-100 hover:text-destructive"
                :aria-label="`Delete ${g.title}`"
                title="Delete"
                @click="askRemove(g)"
              ><Trash2 class="size-3.5" /></Button>
            </div>
          </div>
        </li>
      </GlideList>
    </ul>

    <EmptyNote v-else-if="guides">
      <p>No guided reviews yet.</p>
      <p>
        Let an agent build one: add gitura as an MCP server with the command <code class="rounded bg-muted px-1 font-mono text-xs">gitura mcp</code>,
        then ask it to walk you through a set of PRs. Or open a <code class="rounded bg-muted px-1 font-mono text-xs">tour.json</code> someone shared.
      </p>
    </EmptyNote>
    <PageState v-else-if="loadError" title="Could not load guided reviews" :error="loadError" @retry="load" />
    <ConfirmDialog v-model:open="confirmOpen" :title="`Delete “${deleting?.title}”?`" confirm="Delete" :action="remove">
      This deletes its verdicts, comments and conversation. Reviews already posted on GitHub stay. You can’t undo this.
    </ConfirmDialog>
  </IndexPage>
</template>
