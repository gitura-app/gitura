<script lang="ts">
import { toast } from 'vue-sonner'
import { proposalEdits } from '@/composables/useProposals'
import { addToReplyDraft } from './ReplyComposer.vue'

/** Moves the user's text for proposal id, which went away without them, into its thread's reply box. */
export function rescueEdit(id: string): void {
  const edit = proposalEdits[id]
  delete proposalEdits[id]
  const text = edit?.body?.trim()
  if (!text) return
  addToReplyDraft(edit.thread_id, text)
  toast('A reply you edited was posted or withdrawn somewhere else. Your text is in the thread’s reply box.', { duration: 10_000 })
}
</script>

<script setup lang="ts">
import { computed, inject, nextTick, ref, useTemplateRef } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { Eye, Pencil, Sparkles } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/textarea'
import { ShortcutHint } from '@/components/layout'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import SwapBox from '@/components/motion/SwapBox.vue'
import { collapse, collapsible } from '@/components/motion/motion'
import { PROPOSAL_POSTED, useProposals } from '@/composables/useProposals'
import { useReviewPR } from '@/composables/useReviewTarget'
import { errorMessage } from '@/lib/utils'
import { prMapKey } from '@/lib/pr/prKey'
import type * as model from '@/types/model'

/** A reply an agent proposes to a review thread, for the user to edit, post or discard. */
const props = defineProps<{
  proposal: model.ReplyProposal
  /** The thread it answers; without one, as when it was deleted, the reply can only be discarded. */
  thread?: model.CommentThreadDTO
}>()

const { post, discard, isSending, isWaiting } = useProposals(useReviewPR())
const showPosted = inject(PROPOSAL_POSTED, () => {})

const edit = computed(() => proposalEdits[props.proposal.id])
const body = computed(() => edit.value?.body ?? props.proposal.body)
const resolve = computed(() => edit.value?.resolve ?? props.proposal.resolve)
const edited = computed(() => edit.value?.body !== undefined && edit.value.body !== props.proposal.body)

function change(next: { body?: string; resolve?: boolean }): void {
  const at = edited.value && edit.value ? edit.value.at : props.proposal.created_at
  const merged = { ...edit.value, ...next, at, pr: prMapKey(props.proposal), thread_id: props.proposal.thread_id }
  // Text typed back to the draft is no edit, and must not hold off a revision. After a failed post the draft is the
  // user's own text, which stays theirs.
  if (next.body === props.proposal.body && !props.proposal.error) {
    delete merged.body
    readAt.value = props.proposal.created_at
  }
  proposalEdits[props.proposal.id] = merged
}

// The draft this view opened with; one that replaces it is announced, as the text changes under the reader.
const readAt = ref(props.proposal.created_at)
const revision = computed<'' | 'kept' | 'shown'>(() => {
  if (edited.value) return edit.value?.at === props.proposal.created_at ? '' : 'kept'
  // A failed post stores the user's text as the proposal's: that is no news to them.
  return edit.value?.body !== undefined || props.proposal.created_at === readAt.value ? '' : 'shown'
})
function takeRevision(): void {
  delete proposalEdits[props.proposal.id]
  readAt.value = props.proposal.created_at
}

// A post holds the reply for three minutes; one that takes longer died with the program that ran it.
const POST_DIES_MS = 3 * 60_000
const now = ref(Date.now())
useIntervalFn(() => (now.value = Date.now()), 5_000)
const posting = computed(() => props.proposal.status === 'posting')
const died = computed(() => posting.value && now.value - Date.parse(props.proposal.updated_at) > POST_DIES_MS)
const sending = computed(() => isSending(props.proposal.id))
const busy = computed(() => sending.value || (posting.value && !died.value))

const editing = ref(false)
const textBox = useTemplateRef<InstanceType<typeof Textarea>>('textBox')
const editButton = useTemplateRef<InstanceType<typeof Button>>('editButton')
/** Swaps the text box and its preview; focus follows, as the element that had it is gone. */
async function setEditing(on: boolean): Promise<void> {
  editing.value = on
  await nextTick()
  const el: unknown = (on ? textBox : editButton).value?.$el
  if (el instanceof HTMLElement) el.focus()
}
const localError = ref('')
const error = computed(() => (busy.value ? '' : localError.value || errorMessage(props.proposal.error ?? '')))

/** Shows why handling the reply failed: on the card, or in a toast when that is gone. */
function failed(err: unknown): void {
  if (isWaiting(props.proposal.id)) {
    localError.value = errorMessage(err)
    return
  }
  toast.error('This reply was already posted or discarded somewhere else.')
  rescueEdit(props.proposal.id)
}

async function send(): Promise<void> {
  if (busy.value || !props.thread || !body.value.trim()) return
  localError.value = ''
  try {
    const posted = await post(props.proposal.id, body.value, resolve.value && !props.thread.resolved)
    showPosted(posted)
  } catch (err) {
    failed(err)
  }
}

const confirming = ref(false)
async function drop(): Promise<void> {
  confirming.value = false
  if (busy.value) return
  localError.value = ''
  try {
    await discard(props.proposal.id)
  } catch (err) {
    failed(err)
  }
}

function onKeydown(event: KeyboardEvent): void {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault()
    void send()
  } else if (event.key === 'Escape') {
    event.preventDefault()
    void setEditing(false)
  }
}
</script>

<template>
  <div role="group" :aria-label="`Reply proposed by ${proposal.source}`" class="rounded-md border border-info/40 bg-info-bg/5 px-3 py-2.5 font-sans text-sm">
    <div class="flex min-h-6 items-center gap-2">
      <Sparkles class="size-3.5 shrink-0 text-info" aria-hidden="true" />
      <span class="min-w-0 truncate" :title="proposal.source"><span class="font-medium">Proposed reply</span><span class="ml-1.5 text-xs text-muted-foreground">{{ proposal.source }}</span></span>
      <Button v-if="thread" ref="editButton" variant="ghost" size="2xs" class="ml-auto text-muted-foreground" :disabled="busy" @click="setEditing(!editing)">
        <component :is="editing ? Eye : Pencil" class="size-3.5" />{{ editing ? 'Preview' : 'Edit' }}
      </Button>
    </div>
    <p v-if="proposal.note" class="mt-1 text-xs break-words whitespace-pre-line text-muted-foreground">{{ proposal.note }}</p>

    <Transition v-bind="collapse">
      <div v-if="revision" :class="collapsible" role="status">
        <div class="min-h-0">
          <p class="flex flex-wrap items-center gap-x-2 gap-y-1 pt-2 text-xs text-info">
            {{ revision === 'kept' ? 'The agent revised this reply. Your edits are kept.' : 'The agent revised this reply.' }}
            <Button v-if="revision === 'kept'" variant="outline" size="2xs" class="text-foreground" :disabled="busy" @click="takeRevision">Use the new text</Button>
          </p>
        </div>
      </div>
    </Transition>

    <SwapBox class="mt-2">
      <Textarea
        v-if="editing && thread"
        ref="textBox"
        :model-value="body"
        rows="3"
        class="resize-none bg-background"
        aria-label="Reply"
        :disabled="busy"
        @update:model-value="(v: string | number) => change({ body: String(v) })"
        @keydown="onKeydown"
      />
      <div v-else class="rounded-md bg-background/70 px-3 py-2"><PlainMarkdownBody :content="body" /></div>
    </SwapBox>

    <Transition v-bind="collapse">
      <div v-if="error || died" :class="collapsible">
        <div class="min-h-0">
          <p role="alert" class="pt-2 text-xs break-words text-danger">{{ error || "gitura stopped before GitHub confirmed this reply. Post it again: it won’t appear twice." }}</p>
        </div>
      </div>
    </Transition>

    <div class="mt-2 flex flex-wrap items-center gap-2">
      <label v-if="thread && !thread.resolved" class="flex cursor-pointer items-center gap-2 text-xs select-none max-md:min-h-9">
        <Checkbox :model-value="resolve" :disabled="busy" @update:model-value="(v) => change({ resolve: v === true })" />
        Resolve thread
      </label>
      <ShortcutHint v-if="editing && thread" keys="Ctrl+Enter" class="max-md:hidden">to post</ShortcutHint>
      <span class="ml-auto flex items-center gap-2">
        <Button variant="ghost" size="sm" :disabled="busy" @click="edited ? (confirming = true) : drop()">Discard</Button>
        <Button v-if="thread" size="sm" :disabled="busy || !body.trim()" @click="send"><BusyLabel :busy="busy">{{ died ? 'Post again' : 'Post reply' }}</BusyLabel></Button>
      </span>
    </div>

    <Dialog v-model:open="confirming">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Discard proposed reply?</DialogTitle>
          <DialogDescription>This also deletes the changes you made to it.</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="ghost" @click="confirming = false">Cancel</Button>
          <Button variant="destructive" @click="drop">Discard reply</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
