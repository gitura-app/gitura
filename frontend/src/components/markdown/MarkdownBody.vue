<script setup lang="ts">
import { computed, ref, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { renderGitHubMarkdown } from '@/lib/markdown/markdown'
import { onTaskChange, type TaskToggle } from '@/lib/markdown/taskList'
import { glideDetails, keepDetailsOpen, settleDetails } from './detailsGlide'
import { renderMermaid } from './mermaid'
import { defaultCommandFor } from '@/composables/useCommands'
import { copyText } from '@/lib/platform/openExternal'

interface RunCommandEntry {
  name: string
  command: string
}

const props = defineProps<{
  content: string
  /** When provided, run split-buttons are injected on each code block */
  runCommands?: RunCommandEntry[]
  onRunCode?: (commandName: string, text: string, threadRootId: number, commentId: number) => void
  /** Thread root ID to associate runs with */
  threadRootId?: number
  /** Comment ID to associate runs with */
  commentId?: number
  toggleTask?: TaskToggle
  /** Index of this part's first checkbox within the whole comment body. */
  taskIndexOffset?: number
}>()

const containerRef = ref<HTMLElement | null>(null)
keepDetailsOpen(containerRef)
renderMermaid(containerRef)
function closeOpenDropdowns(): void {
  containerRef.value?.querySelectorAll('.run-btn-chevron').forEach((button) => button.setAttribute('aria-expanded', 'false'))
}

function handleDocumentClick(event: MouseEvent): void {
  const target = event.target
  if (!(target instanceof Element)) {
    closeOpenDropdowns()
    return
  }

  if (target.closest('.run-split')) {
    return
  }

  closeOpenDropdowns()
}

const html = computed(() => renderGitHubMarkdown(props.content, { tasks: !!props.toggleTask }))

const PLAY_SVG = `<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="6 3 20 12 6 21 6 3"/></svg>`
const CHEVRON_SVG = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>`

async function attachCopyButtons(): Promise<void> {
  await nextTick()
  const container = containerRef.value
  if (!container) return

  const commands = props.runCommands ?? []
  const primaryCmd = commands.find((c) => c.name === defaultCommandFor('code')) ?? commands[0] ?? null

  container.querySelectorAll<HTMLElement>('pre').forEach((pre) => {
    // Skip if already wrapped.
    if (pre.parentElement?.classList.contains('code-block-wrapper')) return

    const wrapper = document.createElement('div')
    wrapper.className = 'code-block-wrapper'
    pre.before(wrapper)
    wrapper.appendChild(pre)

    // ── Copy button (leftmost) ──────────────────────────────────────────────
    const copyBtn = document.createElement('button')
    copyBtn.className = 'copy-btn'
    // Both labels share one cell, so the result fades over "Copy" and the button keeps its width.
    const idleLabel = document.createElement('span')
    idleLabel.textContent = 'Copy'
    const resultLabel = document.createElement('span')
    resultLabel.textContent = 'Copied!'
    copyBtn.append(idleLabel, resultLabel)
    copyBtn.setAttribute('aria-label', 'Copy code')
    copyBtn.addEventListener('click', async () => {
      const text = pre.querySelector('code')?.innerText ?? pre.innerText
      try {
        await copyText(text)
        resultLabel.textContent = 'Copied!'
        copyBtn.dataset.result = 'copied'
      } catch {
        resultLabel.textContent = 'Failed'
        copyBtn.dataset.result = 'failed'
      } finally {
        setTimeout(() => delete copyBtn.dataset.result, 2000)
      }
    })
    // ── Run split button (rightmost, only when commands provided) ──────────
    if (commands.length > 0 && props.onRunCode) {
      const onRunCode = props.onRunCode

      const splitWrap = document.createElement('div')
      splitWrap.className = 'run-split'

      // Primary run button
      const runBtn = document.createElement('button')
      runBtn.className = 'run-btn run-btn-primary'
      runBtn.setAttribute('aria-label', `Run code with ${primaryCmd?.name ?? 'command'}`)
      runBtn.innerHTML = PLAY_SVG
      runBtn.addEventListener('click', () => {
        if (!primaryCmd) return
        const text = pre.querySelector('code')?.innerText ?? pre.innerText
        onRunCode(primaryCmd.name, text, props.threadRootId ?? 0, props.commentId ?? 0)
      })
      splitWrap.appendChild(runBtn)

      // Chevron button + dropdown (only when >1 commands)
      if (commands.length > 1) {
        const chevronBtn = document.createElement('button')
        chevronBtn.className = 'run-btn run-btn-chevron'
        chevronBtn.setAttribute('aria-label', 'Run with a different command')
        chevronBtn.setAttribute('aria-haspopup', 'menu')
        chevronBtn.setAttribute('aria-expanded', 'false')
        chevronBtn.innerHTML = CHEVRON_SVG

        const dropdown = document.createElement('div')
        dropdown.className = 'run-dropdown'
        dropdown.setAttribute('role', 'menu')
        dropdown.setAttribute('aria-label', 'Run with a different command')

        const label = document.createElement('div')
        label.className = 'run-dropdown-label'
        label.textContent = 'Run with…'
        dropdown.appendChild(label)

        commands.forEach((cmd) => {
          const item = document.createElement('button')
          item.className = 'run-dropdown-item'
          item.setAttribute('role', 'menuitem')
          item.innerHTML = `<span class="run-dropdown-name">${cmd.name}</span><span class="run-dropdown-cmd">${cmd.command}</span>`
          item.addEventListener('click', (e) => {
            e.stopPropagation()
            closeOpenDropdowns()
            chevronBtn.focus()
            const text = pre.querySelector('code')?.innerText ?? pre.innerText
            onRunCode(cmd.name, text, props.threadRootId ?? 0, props.commentId ?? 0)
          })
          dropdown.appendChild(item)
        })

        chevronBtn.addEventListener('click', (e) => {
          e.stopPropagation()
          const open = chevronBtn.getAttribute('aria-expanded') === 'true'
          closeOpenDropdowns()
          chevronBtn.setAttribute('aria-expanded', String(!open))
          // WebKit on macOS doesn't focus a clicked button, and the keys below need focus here.
          chevronBtn.focus()
        })

        splitWrap.addEventListener('keydown', (e) => {
          if (chevronBtn.getAttribute('aria-expanded') !== 'true') return
          const items = Array.from(dropdown.querySelectorAll<HTMLElement>('.run-dropdown-item'))
          const at = items.findIndex((item) => item === document.activeElement)
          if (e.key === 'Escape') {
            closeOpenDropdowns()
            chevronBtn.focus()
          } else if (e.key === 'ArrowDown') items[(at + 1) % items.length].focus()
          else if (e.key === 'ArrowUp') items[at > 0 ? at - 1 : items.length - 1].focus()
          else return
          e.preventDefault()
          // Escape would also close the dialog or panel around the comment.
          e.stopPropagation()
        })

        splitWrap.appendChild(chevronBtn)
        splitWrap.appendChild(dropdown)
      }

      wrapper.appendChild(splitWrap)
    }

    wrapper.appendChild(copyBtn)
  })
}

watch(html, attachCopyButtons, { immediate: true })

onMounted(() => document.addEventListener('click', handleDocumentClick))
onBeforeUnmount(() => document.removeEventListener('click', handleDocumentClick))
</script>

<template>
  <div
    ref="containerRef"
    class="markdown-body text-sm break-words text-foreground"
    @change="onTaskChange($event, toggleTask, taskIndexOffset)"
    @click="glideDetails"
    @transitionend="settleDetails"
    @transitioncancel="settleDetails"
    v-html="html"
  />
</template>

<style scoped>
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
.markdown-body :deep(.code-block-wrapper) {
  position: relative;
  margin: 0.5em 0;
}
.markdown-body :deep(.code-block-wrapper:hover .copy-btn),
.markdown-body :deep(.code-block-wrapper:focus-within .copy-btn) {
  opacity: 1;
  transition-duration: 0s;
}
.markdown-body :deep(pre) {
  background: var(--color-muted);
  border: 1px solid var(--color-border);
  border-radius: 6px;
  overflow-x: auto;
  font-size: 0.9em;
  margin: 0;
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
.markdown-body :deep(.copy-btn) {
  position: absolute;
  top: 0.4rem;
  right: 3.5rem;
  opacity: 0;
  transition: opacity var(--transition-duration-faster), background-color var(--transition-duration-fast),
    color var(--transition-duration-fast), border-color var(--transition-duration-fast);
  padding: 0 0.55rem;
  height: 1.5rem;
  box-sizing: border-box;
  border-radius: 4px;
  font-size: 0.7rem;
  font-family: inherit;
  cursor: pointer;
  background: var(--color-background);
  color: var(--color-foreground);
  border: 1px solid var(--color-border);
  line-height: 1;
  display: grid;
  place-items: center;
}
.markdown-body :deep(.copy-btn > span) {
  grid-area: 1 / 1;
  transition: opacity var(--transition-duration-fast) var(--ease-out);
}
.markdown-body :deep(.copy-btn:not([data-result]) > span:last-child),
.markdown-body :deep(.copy-btn[data-result] > span:first-child) {
  opacity: 0;
}
.markdown-body :deep(.copy-btn:hover) {
  background: color-mix(in srgb, var(--color-foreground) 10%, var(--color-background));
}
.markdown-body :deep(.copy-btn[data-result='copied']) {
  color: var(--color-primary);
  border-color: var(--color-primary);
}
/* run split: positioned to the right of copy btn */
.markdown-body :deep(.run-split) {
  position: absolute;
  top: 0.4rem;
  right: 0.4rem;
  display: flex;
  align-items: stretch;
  gap: 0;
  opacity: 0;
  transition: opacity var(--transition-duration-faster);
  border-radius: 4px;
  height: 1.5rem;
  box-sizing: border-box;
}
.markdown-body :deep(.code-block-wrapper:hover .run-split),
.markdown-body :deep(.code-block-wrapper:focus-within .run-split) {
  opacity: 1;
  transition-duration: 0s;
}
@media (width < 48rem) {
  .markdown-body :deep(.copy-btn),
  .markdown-body :deep(.run-split) {
    opacity: 1;
  }
}
.markdown-body :deep(.run-btn) {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0 0.4rem;
  font-size: 0.7rem;
  cursor: pointer;
  background: var(--color-background);
  color: #22c55e;
  border: 1px solid var(--color-border);
  line-height: 1;
  transition: background-color var(--transition-duration-fast);
  box-sizing: border-box;
}
.markdown-body :deep(.run-btn:hover) {
  background: color-mix(in srgb, var(--color-foreground) 10%, var(--color-background));
}
.markdown-body :deep(.run-btn-primary) {
  border-radius: 4px 0 0 4px;
  border-right: none;
}
.markdown-body :deep(.run-btn-chevron) {
  border-radius: 0 4px 4px 0;
  padding-left: 0.3rem;
  padding-right: 0.3rem;
  margin-left: -1px;
}
/* dropdown: kept in the layout so it can fade both ways; max-height stops the closed menu adding scroll height */
.markdown-body :deep(.run-dropdown) {
  visibility: hidden;
  opacity: 0;
  transform: scale(0.96);
  transform-origin: top right;
  max-height: 0;
  overflow: hidden;
  transition: opacity var(--transition-duration-faster) var(--ease-out), transform var(--transition-duration-faster) var(--ease-out),
    visibility var(--transition-duration-faster), max-height 0s var(--transition-duration-faster);
  position: absolute;
  top: calc(100% + 4px);
  right: 0;
  z-index: 50;
  min-width: 180px;
  border-radius: 6px;
  border: 1px solid var(--color-border);
  background: var(--color-popover, var(--color-background));
  box-shadow: 0 4px 12px rgba(0,0,0,0.15);
  padding: 4px 0;
}
.markdown-body :deep(.run-btn-chevron[aria-expanded='true'] + .run-dropdown) {
  visibility: visible;
  opacity: 1;
  transform: none;
  max-height: none;
  transition: opacity var(--transition-duration-fast) var(--ease-out), transform var(--transition-duration-fast) var(--ease-out),
    visibility var(--transition-duration-fast);
}
.markdown-body :deep(.run-dropdown-label) {
  padding: 4px 10px 2px;
  font-size: 0.65rem;
  color: var(--color-muted-foreground);
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.markdown-body :deep(.run-dropdown-item) {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 1px;
  width: 100%;
  padding: 5px 10px;
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: none;
  color: var(--color-foreground);
  transition: background-color var(--transition-duration-fast);
}
.markdown-body :deep(.run-dropdown-item:hover) {
  background: color-mix(in srgb, var(--color-foreground) 8%, var(--color-popover, var(--color-background)));
}
.markdown-body :deep(.run-dropdown-name) {
  font-size: 0.75rem;
  font-weight: 500;
}
.markdown-body :deep(.run-dropdown-cmd) {
  font-size: 0.65rem;
  font-family: var(--font-mono);
  color: var(--color-muted-foreground);
  max-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  padding-left: 1.4em;
  margin: 0.4em 0;
}
.markdown-body :deep(li) {
  margin: 0.15em 0;
}
.markdown-body :deep(blockquote) {
  border-left: 3px solid var(--color-border);
  padding-left: 0.75em;
  color: var(--color-muted-foreground);
  margin: 0.4em 0;
}
.markdown-body :deep(h1),
.markdown-body :deep(h2),
.markdown-body :deep(h3),
.markdown-body :deep(h4) {
  font-weight: 600;
  margin: 0.5em 0 0.25em;
  line-height: 1.3;
}
.markdown-body :deep(hr) {
  border: none;
  border-top: 1px solid var(--color-border);
  margin: 0.5em 0;
}
.markdown-body :deep(strong) {
  font-weight: 600;
}
.markdown-body :deep(em) {
  font-style: italic;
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
