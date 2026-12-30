<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useTemplateRef, watch } from 'vue'
import { Check, Inbox } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Switch } from '@/components/ui/switch'
import GlideList from '@/components/motion/GlideList.vue'
import { PageState, SidePane } from '@/components/layout'
import RunPanel from '@/components/run/RunPanel.vue'
import InboxItemView from '@/components/inbox/InboxItemView.vue'
import InboxSourceChip from '@/components/inbox/InboxSourceChip.vue'
import InboxStatusDot from '@/components/inbox/InboxStatusDot.vue'
import { DismissInboxItem, GetInboxItem, ListInboxItems, RespondInboxItem, StopInboxReply } from '@/api/inbox'
import type * as model from '@/types/model'
import { onEvent } from '@/lib/platform/events'
import { useRefreshKey } from '@/composables/useRefreshKey'
import { useMobile, usePaneBack } from '@/composables/useMobile'
import { snippet, sourceHue } from '@/lib/agents/inbox'
import { formatAge } from '@/lib/time'
import { ROW_PAD, rowTone } from '@/lib/listRow'
import { errorMessage } from '@/lib/utils'

const items = ref<model.InboxItem[] | null>(null)
const loadError = ref('')
const showDone = ref(false)
const source = ref<string>()
const selectedId = ref<string>()
const selected = ref<model.InboxItem | null>(null)
const sending = ref<string | null>(null)
const runPanelOpen = ref(false)
const view = useTemplateRef<InstanceType<typeof InboxItemView>>('view')
const mobile = useMobile()

usePaneBack(() => selectedId.value !== undefined, 'Back to inbox', () => (selectedId.value = undefined))

const rows = computed(() => (items.value ?? []).filter((i) => (showDone.value || i.status !== 'done') && (!source.value || i.source === source.value)))
const openCount = computed(() => (items.value ?? []).filter((i) => i.status === 'open').length)

// Refreshes can overlap; only the latest one's answer counts, so an older list can't bring back a dismissed item.
let latestList = 0
async function load(): Promise<void> {
  const seq = ++latestList
  try {
    const list = await ListInboxItems()
    if (seq !== latestList) return
    items.value = list
    loadError.value = ''
    // A phone starts on the list, and goes back to it when the open item goes away.
    if (!selectedId.value || !list.some((i) => i.id === selectedId.value)) selectedId.value = mobile.value ? undefined : list.find((i) => i.status !== 'done')?.id
  } catch (err) {
    if (seq !== latestList) return
    // A failed refresh keeps the list on screen.
    if (items.value) toast.error('Could not refresh the inbox: ' + errorMessage(err))
    else loadError.value = errorMessage(err)
  }
}

let latestItem = 0
async function loadItem(): Promise<void> {
  const id = selectedId.value
  const seq = ++latestItem
  if (!id) {
    selected.value = null
    return
  }
  try {
    const it = await GetInboxItem(id)
    if (seq === latestItem) selected.value = it
  } catch (err) {
    if (seq === latestItem) toast.error('Could not load the item: ' + errorMessage(err))
  }
}
watch(selectedId, () => void loadItem())

// A filter that hides the open item moves the selection to the first item still shown, so the pane never shows a hidden one.
watch(rows, (shown) => {
  if (selectedId.value && !shown.some((i) => i.id === selectedId.value)) selectedId.value = mobile.value ? undefined : shown[0]?.id
})

async function respond(actionId: string, text: string): Promise<void> {
  const it = selected.value
  if (!it) return
  sending.value = actionId
  try {
    selected.value = await RespondInboxItem(it.id, actionId, text)
    view.value?.clearDraft(it.id)
    if (it.reply_command) runPanelOpen.value = true
  } catch (err) {
    toast.error('Could not send your response: ' + errorMessage(err))
  } finally {
    sending.value = null
  }
}

async function dismiss(it: Pick<model.InboxItem, 'id' | 'title'>): Promise<void> {
  if (selected.value?.id === it.id) sending.value = 'dismiss'
  try {
    await DismissInboxItem(it.id)
    toast(`Dismissed “${it.title}”`)
  } catch (err) {
    toast.error('Could not dismiss: ' + errorMessage(err))
  } finally {
    sending.value = null
  }
}

async function stop(): Promise<void> {
  const it = selected.value
  if (!it) return
  sending.value = 'stop'
  try {
    await StopInboxReply(it.id)
  } catch (err) {
    toast.error('Could not stop the reply command: ' + errorMessage(err))
  } finally {
    sending.value = null
  }
}

function dismissSelected(): void {
  if (selected.value) void dismiss(selected.value)
}

function filter(s: string | undefined): void {
  source.value = source.value === s ? undefined : s
}

const off = onEvent<model.InboxUpdate>('inbox:updated', (data) => {
  void load()
  if (!data.item_id || data.item_id === selectedId.value) void loadItem()
})
useRefreshKey(() => Promise.all([load(), loadItem()]))
onMounted(load)
onUnmounted(off)
</script>

<template>
  <PageState v-if="loadError && !items" class="h-full" title="Could not load the inbox" :error="loadError" @retry="load" />
  <div v-else class="grid h-full grid-cols-[20rem_minmax(0,1fr)] max-md:grid-cols-[minmax(0,1fr)]">
    <SidePane aria-label="Inbox items" :mobile-hidden="selectedId !== undefined || items?.length === 0">
      <template #header>
        <InboxSourceChip v-if="source" :source="source" :hue="sourceHue(source)" active clearable @pick="filter(undefined)" />
        <span v-else class="tabular-nums text-muted-foreground">{{ openCount }} open</span>
        <label class="ml-auto flex shrink-0 items-center gap-2 text-muted-foreground">Show done <Switch v-model="showDone" /></label>
      </template>
      <div class="min-h-0 flex-1 overflow-y-auto">
        <GlideList v-slot="{ item: i }" :items="rows" :item-key="(i) => i.id">
          <!-- minmax(0,1fr): a long title truncates instead of widening the row past the list. -->
          <div class="grid grid-cols-[minmax(0,1fr)]">
            <!-- The title button stretches over the row; the chip and Dismiss sit above it, so no button nests in another. -->
            <div
              class="group relative flex min-h-0 items-start gap-2.5 ring-inset ring-ring transition-colors duration-fast has-focus-visible:ring-2"
              :class="[ROW_PAD, rowTone(i.id === selectedId)]"
            >
              <span class="mt-2"><InboxStatusDot :status="i.status" /></span>
              <span class="min-w-0 flex-1">
                <span class="flex h-5 items-center gap-2 text-xs text-muted-foreground">
                  <InboxSourceChip
                    :source="i.source"
                    :hue="sourceHue(i.source)"
                    :active="source === i.source"
                    class="relative z-10 min-w-0"
                    @pick="filter(i.source)"
                  />
                  <!-- The age and Dismiss swap on hover; a phone has none, so it shows both side by side. -->
                  <span class="ml-auto grid shrink-0 justify-items-end [grid-template-areas:'slot'] max-md:flex max-md:items-center max-md:gap-2">
                    <span class="tabular-nums [grid-area:slot]" :class="i.status !== 'done' && 'md:group-hover:invisible md:group-has-focus-visible:invisible'">
                      {{ i.status === 'actioned' ? 'Sent' : formatAge(i.created_at) }}
                    </span>
                    <button
                      v-if="i.status !== 'done'"
                      type="button"
                      class="invisible relative z-10 inline-flex items-center gap-1 rounded-md border border-border bg-background px-1.5 py-px text-xs text-foreground [grid-area:slot] transition-colors duration-fast hover:bg-accent focus-visible:visible group-hover:visible group-has-focus-visible:visible max-md:visible max-md:after:absolute max-md:after:-inset-2"
                      :aria-label="`Dismiss ${i.title}`"
                      @click="dismiss(i)"
                    ><Check class="size-3" aria-hidden="true" />Dismiss</button>
                  </span>
                </span>
                <button
                  type="button"
                  data-vim-item
                  class="mt-1 block w-full truncate text-left text-sm outline-none after:absolute after:inset-0"
                  :class="i.status === 'open' ? 'font-medium' : 'text-muted-foreground'"
                  :aria-current="i.id === selectedId ? 'true' : undefined"
                  @click="selectedId = i.id"
                >{{ i.title }}</button>
                <span class="line-clamp-2 text-xs text-muted-foreground">{{ snippet(i) }}</span>
              </span>
            </div>
          </div>
        </GlideList>
        <PageState v-if="items?.length && !rows.length">{{ source ? `Nothing open from ${source}.` : 'Nothing waits on you.' }}</PageState>
      </div>
    </SidePane>

    <div class="flex min-h-0 min-w-0 flex-col" :class="selectedId === undefined && items?.length !== 0 && 'max-md:hidden'">
      <InboxItemView
        v-if="selected && selected.id === selectedId"
        ref="view"
        :key="selected.id"
        class="min-h-0 flex-1 animate-in fade-in-0 animation-duration-fast"
        :item="selected"
        :sending="sending"
        @respond="respond"
        @dismiss="dismissSelected"
        @stop="stop"
        @filter="filter"
      />
      <PageState v-else-if="items && !items.length" :icon="Inbox" title="No decisions waiting.">
        <p class="max-w-md">
          Agents and scripts post here when they need you to decide something. An agent can call
          <code class="rounded bg-muted px-1 font-mono text-xs">post_inbox_item</code> through
          <code class="rounded bg-muted px-1 font-mono text-xs">gitura mcp</code>, and a script can pipe JSON to
          <code class="rounded bg-muted px-1 font-mono text-xs">gitura inbox post</code>.
        </p>
      </PageState>
      <div v-else class="flex-1" />
      <RunPanel :open="runPanelOpen" @close="runPanelOpen = false" />
    </div>
  </div>
</template>
