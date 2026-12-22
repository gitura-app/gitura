<script setup lang="ts">
/**
 * CommentBody — renders a PR comment body with interactive code blocks.
 *
 * Text segments are passed to MarkdownBody (full markdown rendering with syntax
 * highlighting). Fenced code blocks are extracted and rendered via
 * CodeBlockWithRunner, which adds a run button overlay:
 *  - Any fenced block gets a hover-visible "Run with command" button.
 *  - Blocks tagged ```run get a persistently-visible "Run" button.
 */
import { computed } from 'vue'
import { toast } from 'vue-sonner'
import { errorMessage } from '@/lib/utils'
import MarkdownBody from '@/components/markdown/MarkdownBody.vue'
import CodeBlockWithRunner from '@/components/run/CodeBlockWithRunner.vue'
import { parseCodeBlocks } from '@/lib/markdown/codeBlocks'
import { countTaskListItems } from '@/lib/markdown/markdown'
import type { TaskToggle } from '@/lib/markdown/taskList'
import type * as model from '@/types/model'
import { useReviewTarget } from '@/composables/useReviewTarget'
import { runCommands } from '@/composables/useRuns'

const props = defineProps<{
  content: string
  commands: model.CommandDTO[]
  threadRootId?: number
  commentId?: number
  toggleTask?: TaskToggle
}>()

const emit = defineEmits<{
  (e: 'ran'): void
}>()

const target = useReviewTarget()

const segments = computed(() => parseCodeBlocks(props.content))

const taskOffsets = computed(() => {
  if (!props.toggleTask) return []
  let seen = 0
  return segments.value.map((seg) => {
    const offset = seen
    if (seg.type === 'text') seen += countTaskListItems(seg.content)
    return offset
  })
})

/**
 * Callback passed to MarkdownBody for run buttons on rendered code blocks.
 * Runs the primary command with the given text as input.
 */
function handleRunCode(commandName: string, text: string, threadRootId: number, commentId: number): void {
  void runCommands(target(), [commandName], text, { thread_root_id: threadRootId, comment_id: commentId })
    .then(() => emit('ran'))
    .catch((err: unknown) => toast.error('Could not run the command: ' + errorMessage(err)))
}

const runCodeCallback = computed(() =>
  props.commands.length > 0 ? handleRunCode : undefined
)
</script>

<template>
  <div class="space-y-1">
    <template v-for="(seg, i) in segments" :key="i">
      <!-- Plain text / inline markdown -->
      <MarkdownBody
        v-if="seg.type === 'text'"
        :content="seg.content"
        :run-commands="commands.length > 0 ? commands : undefined"
        :on-run-code="runCodeCallback"
        :thread-root-id="threadRootId"
        :comment-id="commentId"
        :toggle-task="toggleTask"
        :task-index-offset="taskOffsets[i]"
      />
      <!-- Code block with optional agent runner -->
      <CodeBlockWithRunner
        v-else
        :lang="seg.lang"
        :content="seg.content"
        :is-run="seg.isRun"
        :commands="commands"
        :thread-root-id="threadRootId"
        :comment-id="commentId"
        @ran="emit('ran')"
      />
    </template>
  </div>
</template>
