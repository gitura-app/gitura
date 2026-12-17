import { ref } from 'vue'
import { desktop } from '@/lib/platform/desktop'
import type * as model from '@/types/model'
import { serverBuild } from '@/lib/platform/serverBuild'

/** What a run button sends; each kind can have its own default command. */
export const RUN_KINDS = [
  { id: 'pr', label: 'Pull request', hint: 'Everything on the PR' },
  { id: 'review', label: 'Review', hint: 'A review and the threads it opened' },
  { id: 'thread', label: 'Thread', hint: 'Every comment in it' },
  { id: 'comment', label: 'Comment', hint: "General, or a thread's first" },
  { id: 'reply', label: 'Reply', hint: 'One comment after a thread\'s first' },
  { id: 'draft', label: 'Pending comment', hint: 'Not sent yet' },
  { id: 'code', label: 'Code block', hint: 'A fenced or indented code block in a comment' },
] as const
export type RunKind = (typeof RUN_KINDS)[number]['id']

// Shared so changes made in the settings dialog reach the open review page. null until first loaded.
export const commands = ref<model.CommandDTO[] | null>(null)
/** Default command name per run kind; "all" covers the kinds missing here. */
export const defaultCommands = ref<Record<string, string>>({})

export function defaultCommandFor(kind: RunKind): string {
  return defaultCommands.value[kind] || defaultCommands.value.all || ''
}

// The server build runs nothing for a user, so its tab loads no commands and shows no run buttons.
export async function loadDefaultCommands(): Promise<void> {
  if (serverBuild()) return
  try {
    // A nil Go map arrives as null.
    defaultCommands.value = ((await (await desktop()).GetDefaultCommands()) ?? {}) as Record<string, string>
  } catch {
    // Non-fatal: run buttons fall back to the first command
  }
}

export async function loadCommands(): Promise<void> {
  if (serverBuild()) return
  try {
    commands.value = await (await desktop()).GetCommands()
  } catch {
    // Non-fatal: no run buttons are shown
  }
  await loadDefaultCommands()
}
