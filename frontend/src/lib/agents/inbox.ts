import type * as model from '@/types/model'

// No reds: red means danger on the action buttons next to these.
const HUES = ['bg-sky-500', 'bg-amber-500', 'bg-violet-500', 'bg-emerald-500', 'bg-orange-500', 'bg-cyan-500', 'bg-lime-500', 'bg-indigo-400']

/**
 * A dot colour per source, from its name alone, so it stays the same as sources come and go and registers before the
 * name is read. Two sources can share one; the chip's text still tells them apart.
 */
export function sourceHue(source: string): string {
  let h = 2166136261
  for (const c of source) h = Math.imul(h ^ (c.codePointAt(0) ?? 0), 16777619) >>> 0
  return HUES[h % HUES.length]
}

/** The list's description line, like an email preview: the item's summary, or the start of its body as plain text. */
export function snippet(it: Pick<model.InboxItem, 'summary' | 'body_md'>): string {
  if (it.summary) return it.summary
  return it.body_md
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/^\s*(#+|>|[-*+]|\d+\.|\|.*\||-{3,})\s*/gm, '')
    // Emphasis markers only: an underscore inside a word (SYNC_BATCH_SIZE) stays.
    .replace(/\*\*|(?<!\w)__|__(?!\w)|[*`]|~~/g, '')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 300)
}

/** A short age for a list row: "now", "20 min ago", "6 h ago", then the date. */
export function age(at: string, now = Date.now()): string {
  const min = Math.round((now - new Date(at).getTime()) / 60_000)
  if (min < 1) return 'now'
  if (min < 60) return `${min} min ago`
  if (min < 24 * 60) return `${Math.round(min / 60)} h ago`
  return new Date(at).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}

/** argv as one line a person can read and paste into a POSIX shell. */
export function shellQuote(argv: readonly string[]): string {
  return argv.map((a) => (/^[\w./:@=+,-]+$/.test(a) ? a : `'${a.replaceAll("'", `'\\''`)}'`)).join(' ')
}

/** What happened at an event, in the item's conversation. */
export function eventLabel(e: model.InboxEvent): string {
  switch (e.kind) {
    case 'posted':
      return 'Posted'
    case 'reposted':
      return 'Updated by a new run'
    case 'message':
      return 'Agent replied'
    case 'response':
      if (!e.action_label) return 'You replied'
      return e.text ? `You chose “${e.action_label}” and replied` : `You chose “${e.action_label}”`
    case 'command':
      return e.error ? `Reply command failed${e.exit_code ? ` (exit ${e.exit_code})` : ''}` : 'Reply command finished'
    case 'closed':
      return 'Closed by the agent'
    case 'dismissed':
      return 'You dismissed it'
    default:
      return e.kind
  }
}

/**
 * The error of the item's latest reply command when it failed and nothing has happened since, else "". A command that
 * failed after its agent replied did deliver the response.
 */
export function lastCommandError(it: model.InboxItem): string {
  const last = it.events.at(-1)
  if (last?.kind !== 'command' || it.events.at(-2)?.kind === 'message') return ''
  return last.error ?? ''
}

/** Whether the item waits on a reply command it started: a response after the last command result. */
export function awaitingCommand(it: model.InboxItem): boolean {
  if (it.reply_host) return !!it.reply_state
  if (!it.reply_command) return false
  for (let i = it.events.length - 1; i >= 0; i--) {
    if (it.events[i].kind === 'command') return false
    if (it.events[i].kind === 'response') return true
  }
  return false
}

/** Where a response stands with the agent's machine that runs the item's reply command, as one line; "" when none waits. */
export function replyStatus(it: model.InboxItem): string {
  const host = (it.reply_host ?? '').replace(/^gitura mcp on /, '')
  switch (it.reply_state) {
    case 'queued':
      return `Waiting for ${host} to collect your response…`
    case 'running': {
      const since = it.reply_started_at ? new Date(it.reply_started_at).toLocaleTimeString(undefined, { timeStyle: 'short' }) : ''
      return since ? `Running the reply command on ${host} since ${since}…` : `Running the reply command on ${host}…`
    }
    case 'stopping':
      return `Stopping the reply command on ${host}…`
    default:
      return ''
  }
}
