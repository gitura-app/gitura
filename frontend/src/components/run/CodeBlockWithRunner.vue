<script setup lang="ts">
import { computed } from 'vue'
import type * as model from '@/types/model'
import MarkdownBody from '@/components/markdown/MarkdownBody.vue'
import SplitRunButton from './SplitRunButton.vue'
import { useRuns } from '@/composables/useRuns'

const props = defineProps<{
  lang: string
  content: string
  isRun: boolean
  commands: model.CommandDTO[]
  threadRootId?: number
  commentId?: number
}>()

const emit = defineEmits<{
  (e: 'ran'): void
}>()

useRuns()

// Longer than any run of tildes in the code, which would close it early. Unlike backticks, tildes allow any language tag;
// the space keeps one that starts with a tilde out of the fence.
const fenced = computed(() => {
  const fence = '~'.repeat(Math.max(3, ...Array.from(props.content.matchAll(/~+/g), ([run]) => run.length + 1)))
  return `${fence} ${props.lang}\n${props.content}\n${fence}`
})
</script>

<template>
  <div class="relative group/codeblock">
    <!-- The copy button moves left of the run button and stays while the pointer is on it. -->
    <MarkdownBody
      :content="fenced"
      :class="commands.length > 0 && '[&_.copy-btn]:top-3! [&_.copy-btn]:right-21! group-hover/codeblock:[&_.copy-btn]:opacity-100!'"
    />

    <!-- SplitRunButton: on hover, or always on a phone -->
    <div
      v-if="commands.length > 0"
      class="absolute top-2 right-2 transition-opacity duration-faster opacity-0 max-md:opacity-100 group-hover/codeblock:opacity-100 group-hover/codeblock:duration-0 focus-within:opacity-100 has-[[data-state=open]]:opacity-100"
    >
      <SplitRunButton
        :commands="commands"
        kind="code"
        :input="content"
        :thread-root-id="threadRootId"
        :comment-id="commentId"
        size="sm"
        @ran="emit('ran')"
      />
    </div>
  </div>
</template>
