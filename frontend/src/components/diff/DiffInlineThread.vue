<script setup lang="ts">
import { computed, inject, onMounted, provide, ref, watch } from 'vue'
import { ChevronRight, CheckCircle2, MessageSquare } from '@lucide/vue'
import type * as model from '@/types/model'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import MarkdownBody from '@/components/markdown/MarkdownBody.vue'
import ReplyComposer from '@/components/comment/ReplyComposer.vue'
import EditableComment from '@/components/comment/EditableComment.vue'
import CommentDiffHunk from '@/components/comment/CommentDiffHunk.vue'
import ProposedReply from '@/components/comment/ProposedReply.vue'
import { useAvatarFallback } from '@/composables/useAvatarFallback'
import { taskToggler } from '@/lib/markdown/taskList'
import { markdownPreview } from '@/lib/markdown/markdown'
import GlideList from '@/components/motion/GlideList.vue'
import Reveal from '@/components/motion/Reveal.vue'
import SplitRunButton from '@/components/run/SplitRunButton.vue'
import DiffDraftComment from './DiffDraftComment.vue'
import { commands } from '@/composables/useCommands'
import { threadInput } from '@/lib/runInput'
import { formatShortTimestamp } from '@/lib/time'
import { useReviewPR } from '@/composables/useReviewTarget'
import { PROPOSAL_POSTED, useProposals } from '@/composables/useProposals'
import { collapse, collapsible } from '@/components/motion/motion'

const props = defineProps<{
  thread: model.CommentThreadDTO
  language: string
}>()

const emit = defineEmits<{
  (e: 'resolve', rootId: number): void
  (e: 'unresolve', rootId: number): void
  (e: 'reply-sent', comment: model.ReviewCommentDTO): void
  (e: 'ran'): void
}>()

const pr = useReviewPR()
const cmds = computed(() => commands.value ?? [])

const replyDrafts = inject<(threadId: string) => model.DraftCommentDTO[]>('replyDrafts', () => [])
const drafts = computed(() => replyDrafts(props.thread.node_id))
const { proposalFor } = useProposals(pr)
const proposal = computed(() => proposalFor(props.thread.root_id))

// A pending or proposed reply keeps the thread open, so the reply isn't hidden.
const collapsed = ref((props.thread.resolved || props.thread.outdated) && !drafts.value.length && !proposal.value)
// Through the injected callback, not an event of the card: the card is gone by the time its post answers.
const showPosted = inject(PROPOSAL_POSTED, () => {})
provide(PROPOSAL_POSTED, (posted) => {
  showPosted(posted)
  if (posted.proposal.resolve && !posted.warning) collapsed.value = true
})
watch(() => drafts.value.length, (n, was) => { if (n > was) collapsed.value = false })
const root = computed(() => props.thread.comments[0])
const preview = computed(() => markdownPreview(root.value?.body ?? ''))
const { avatarSrc, handleAvatarError, avatarInitial } = useAvatarFallback()
// Comments the thread opens with don't animate, replies added later do.
let settled = false
onMounted(() => { settled = true })

function toggleResolved(): void {
  if (props.thread.resolved) {
    emit('unresolve', props.thread.root_id)
  } else {
    emit('resolve', props.thread.root_id)
    collapsed.value = true
  }
}
</script>

<template>
  <!-- No shadow, and overflow-clip not overflow-hidden: both made scrolling repaint slowly under WebKitGTK's software rendering. -->
  <div class="relative mx-3 my-2 overflow-clip rounded-md border border-border bg-card font-sans text-card-foreground">
    <button
      type="button"
      class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs transition-colors duration-faster hover:bg-accent/50 hover:duration-0"
      :aria-expanded="!collapsed"
      @click="collapsed = !collapsed"
    >
      <ChevronRight class="h-3.5 w-3.5 shrink-0 text-muted-foreground transition-transform duration-fast" :class="{ 'rotate-90': !collapsed }" />
      <MessageSquare class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
      <span class="font-medium">{{ root?.author_login ?? 'Unknown' }}</span>
      <span class="min-w-0 flex-1 truncate text-muted-foreground transition-opacity duration-fast" :class="{ 'opacity-0': !collapsed }" :aria-hidden="!collapsed">{{ preview }}</span>
      <Reveal axis="x" :open="thread.comments.length > 1" class="shrink-0 text-muted-foreground" :class="{ '-ml-2': thread.comments.length < 2 }">
        {{ Math.max(thread.comments.length - 1, 1) }} repl{{ thread.comments.length > 2 ? 'ies' : 'y' }}
      </Reveal>
      <Reveal axis="x" :open="!!proposal" class="shrink-0" :class="{ '-ml-2': !proposal }">
        <Badge variant="outline" class="border-info/40 text-info" size="sm">Proposed reply</Badge>
      </Reveal>
      <Badge v-if="thread.outdated" variant="secondary" class="shrink-0" size="sm">Outdated</Badge>
      <Reveal axis="x" :open="thread.resolved" class="shrink-0" :class="{ '-ml-2': !thread.resolved }">
        <Badge variant="secondary" class="gap-1" size="sm">
          <CheckCircle2 class="h-3 w-3" /> Resolved
        </Badge>
      </Reveal>
    </button>

    <!-- Stays mounted while collapsed, which keeps an unsent reply. -->
    <Reveal axis="y" :open="!collapsed">
      <div v-if="thread.outdated && root?.diff_hunk" class="border-t border-border p-3">
        <CommentDiffHunk :diff-hunk="root.diff_hunk" :language="language" :tail="4" />
      </div>

      <GlideList v-slot="{ item: comment }" :items="thread.comments" :item-key="(c) => c.id" :appear="settled">
        <div class="grid">
          <div class="min-h-0 min-w-0">
            <div class="border-t border-border px-3 py-2">
              <EditableComment kind="review_comment" :id="comment.id" :target="comment" class="space-y-1">
                <template #header>
                  <div class="flex flex-1 items-center gap-2 text-xs">
                    <img
                      v-if="avatarSrc(`diff:${comment.id}`, comment.author_avatar)"
                      :src="avatarSrc(`diff:${comment.id}`, comment.author_avatar)"
                      :alt="comment.author_login"
                      class="h-5 w-5 rounded-full"
                      @error="handleAvatarError(`diff:${comment.id}`, comment.author_avatar)"
                    />
                    <span
                      v-else
                      class="inline-flex h-5 w-5 items-center justify-center rounded-full bg-muted text-[0.625rem] font-semibold text-muted-foreground"
                      aria-hidden="true"
                    >{{ avatarInitial(comment.author_login) }}</span>
                    <span class="font-medium">{{ comment.author_login }}</span>
                    <span class="text-muted-foreground">{{ formatShortTimestamp(comment.created_at) }}</span>
                  </div>
                  <!-- Stays visible while its own menu is open, when the pointer has left the comment. -->
                  <div
                    v-if="cmds.length > 0"
                    class="opacity-0 transition-opacity duration-faster group-hover/edit:opacity-100 max-md:opacity-100 group-hover/edit:duration-0 focus-within:opacity-100 focus-within:duration-0 has-[[data-state=open]]:opacity-100"
                  >
                    <SplitRunButton
                      :commands="cmds"
                      :kind="comment.id === root?.id ? 'comment' : 'reply'"
                      :input="comment.body"
                      :thread-root-id="thread.root_id"
                      :comment-id="comment.id"
                      @ran="emit('ran')"
                    />
                  </div>
                </template>
                <MarkdownBody :content="comment.body" :toggle-task="taskToggler(pr, 'review_comment', comment.id, comment)" />
              </EditableComment>
            </div>
          </div>
        </div>
      </GlideList>

      <DiffDraftComment v-for="d in drafts" :key="`reply:${d.id}`" :draft="d" />

      <Transition v-bind="collapse">
        <div v-if="proposal" :key="proposal.id" :class="collapsible">
          <div class="min-h-0">
            <div class="border-t border-border p-3">
              <ProposedReply :proposal="proposal" :thread="thread" />
            </div>
          </div>
        </div>
      </Transition>

      <div class="border-t border-border bg-muted/30 px-3 py-2">
        <ReplyComposer :thread-root-id="thread.root_id" @reply-sent="emit('reply-sent', $event)">
          <template #leading>
            <Button variant="outline" size="sm" @click="toggleResolved">
              <!-- Both labels share one cell, so the button keeps its width when they swap. -->
              <span class="grid text-center">
                <span
                  v-for="(label, resolved) in ['Resolve conversation', 'Unresolve']"
                  :key="label"
                  class="[grid-area:1/1] transition-[opacity,visibility] duration-fast"
                  :class="{ 'invisible opacity-0': thread.resolved !== !!resolved }"
                >{{ label }}</span>
              </span>
            </Button>
            <SplitRunButton
              v-if="cmds.length > 0"
              :commands="cmds"
              kind="thread"
              :input="threadInput(thread)"
              :thread-root-id="thread.root_id"
              :comment-id="root?.id"
              label="Run thread"
              @ran="emit('ran')"
            />
          </template>
        </ReplyComposer>
      </div>
    </Reveal>
  </div>
</template>
