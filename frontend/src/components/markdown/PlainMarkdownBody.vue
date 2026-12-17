<script setup lang="ts">
import { computed, ref } from 'vue'
import { renderGitHubMarkdown } from '@/lib/markdown/markdown'
import { onTaskChange, type TaskToggle } from '@/lib/markdown/taskList'
import { glideDetails, keepDetailsOpen, settleDetails } from './detailsGlide'
import { renderMermaid } from './mermaid'

const props = defineProps<{
  content: string
  baseURL?: string
  repoOwner?: string
  repoName?: string
  repoRef?: string
  toggleTask?: TaskToggle
}>()

const container = ref<HTMLElement | null>(null)
keepDetailsOpen(container)
renderMermaid(container)

const html = computed(() => renderGitHubMarkdown(props.content, { ...props, tasks: !!props.toggleTask }))
</script>

<template>
  <div
    ref="container"
    class="markdown-body text-sm break-words text-foreground"
    @change="onTaskChange($event, toggleTask)"
    @click="glideDetails"
    @transitionend="settleDetails"
    @transitioncancel="settleDetails"
    v-html="html"
  />
</template>

<style scoped>
.markdown-body :deep(> :first-child) {
  margin-top: 0;
}

.markdown-body :deep(> :last-child) {
  margin-bottom: 0;
}

.markdown-body :deep(p) {
  margin: 0.4em 0;
}
.markdown-body :deep(p:first-child) {
  margin-top: 0;
}
.markdown-body :deep(p:last-child) {
  margin-bottom: 0;
}
.markdown-body :deep(a) {
  color: var(--color-primary);
  text-decoration: underline;
  cursor: pointer;
}
.markdown-body :deep(summary) {
  cursor: pointer;
  user-select: none;
}
/* detailsGlide.ts sets the heights this runs between. */
.markdown-body :deep(details) {
  cursor: default;
  transition: height var(--transition-duration-base) var(--ease-out);
}
.markdown-body :deep(code) {
  font-family: var(--font-mono);
  font-size: 0.9em;
  background: var(--color-muted);
  border: 1px solid var(--color-border);
  border-radius: 3px;
  padding: 0.1em 0.35em;
}
.markdown-body :deep(pre) {
  background: var(--color-muted);
  border: 1px solid var(--color-border);
  border-radius: 6px;
  overflow-x: auto;
  font-size: 0.9em;
  margin: 0.5em 0;
}
.markdown-body :deep(pre:not(:has(> code))) {
  padding: 0.75rem 1rem;
}
.markdown-body :deep(pre code) {
  font-size: inherit;
  background: transparent;
  border: none;
  padding: 0.75rem 1rem;
  display: block;
  overflow-x: auto;
}
.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  margin: 0.4em 0;
  padding-left: 1.4em;
}
.markdown-body :deep(li) {
  margin: 0.15em 0;
}
.markdown-body :deep(blockquote) {
  margin: 0.5em 0;
  padding-left: 0.9em;
  border-left: 3px solid var(--color-border);
  color: var(--color-muted-foreground);
}
.markdown-body :deep(h1),
.markdown-body :deep(h2),
.markdown-body :deep(h3),
.markdown-body :deep(h4) {
  margin: 0.75em 0 0.35em;
  font-weight: 600;
  line-height: 1.25;
}
.markdown-body :deep(hr) {
  border: 0;
  border-top: 1px solid var(--color-border);
  margin: 0.8em 0;
}
.markdown-body :deep(.mermaid) {
  font-family: var(--font-mono);
  white-space: pre;
  overflow-x: auto;
  margin: 0.5em 0;
}
.markdown-body :deep(.mermaid > svg) {
  display: block;
  margin-inline: auto;
}
</style>
