import { describe, expect, it } from 'vite-plus/test'
import type * as model from '@/types/model'
import { age, awaitingCommand, eventLabel, lastCommandError, replyStatus, shellQuote, snippet, sourceHue } from './inbox'

const event = (over: Partial<model.InboxEvent>): model.InboxEvent => ({ seq: 1, item_id: 'i', kind: 'posted', created_at: '', ...over }) as model.InboxEvent
const item = (events: Partial<model.InboxEvent>[], command = true) =>
  ({ events: events.map(event), reply_command: command ? { argv: ['cat'] } : undefined }) as unknown as model.InboxItem

describe('snippet', () => {
  it('prefers the summary', () => {
    expect(snippet({ summary: 'Short.', body_md: '# Long' })).toBe('Short.')
  })

  it('turns the body into one line of plain text, keeping underscores inside words', () => {
    const body = '## Heading\n\nThe **queue** uses `SYNC_BATCH_SIZE` [here](https://x).\n\n```\ncode\n```\n- one\n> quote'
    expect(snippet({ summary: '', body_md: body })).toBe('Heading The queue uses SYNC_BATCH_SIZE here. one quote')
  })
})

describe('sourceHue', () => {
  it('keeps each source on one colour whatever else is in the list', () => {
    expect(sourceHue('CI watcher')).toBe(sourceHue('CI watcher'))
    expect(sourceHue('Support ticket sweep')).not.toBe(sourceHue('CI watcher'))
    expect(sourceHue('Support ticket sweep')).not.toMatch(/red|rose/)
  })
})

describe('age', () => {
  const now = Date.parse('2026-12-07T12:00:00Z')
  it('reads like a mail list', () => {
    expect(age('2026-12-07T11:59:50Z', now)).toBe('now')
    expect(age('2026-12-07T11:40:00Z', now)).toBe('20 min ago')
    expect(age('2026-12-07T06:00:00Z', now)).toBe('6 h ago')
  })
})

describe('shellQuote', () => {
  it('quotes only what a shell would split or expand', () => {
    expect(shellQuote(['t3', 'thread', 'send', 'thr_1', '-'])).toBe('t3 thread send thr_1 -')
    expect(shellQuote(['sh', '-c', "echo 'hi' $HOME"])).toBe(`sh -c 'echo '\\''hi'\\'' $HOME'`)
  })
})

describe('event labels and command state', () => {
  it('names responses and command results', () => {
    expect(eventLabel(event({ kind: 'response', action_label: 'Send' }))).toBe('You chose “Send”')
    expect(eventLabel(event({ kind: 'response', text: 'hi' }))).toBe('You replied')
    expect(eventLabel(event({ kind: 'command', error: 'boom', exit_code: 2 }))).toBe('Reply command failed (exit 2)')
    expect(eventLabel(event({ kind: 'command' }))).toBe('Reply command finished')
  })

  it('knows when a reply command is running or last failed', () => {
    expect(awaitingCommand(item([{ kind: 'posted' }, { kind: 'response' }]))).toBe(true)
    expect(awaitingCommand(item([{ kind: 'response' }, { kind: 'command' }]))).toBe(false)
    expect(awaitingCommand(item([{ kind: 'response' }], false))).toBe(false)
    const bridged = { ...item([{ kind: 'response' }], false), reply_host: 'gitura mcp on devbox' }
    expect(awaitingCommand({ ...bridged, reply_state: 'queued' })).toBe(true)
    expect(awaitingCommand(bridged)).toBe(false)
    expect(lastCommandError(item([{ kind: 'response' }, { kind: 'command', error: 'boom' }]))).toBe('boom')
    expect(lastCommandError(item([{ kind: 'command', error: 'boom' }, { kind: 'response' }]))).toBe('')
    expect(lastCommandError(item([{ kind: 'response' }, { kind: 'message' }, { kind: 'command', error: 'boom' }]))).toBe('')
  })
})

describe('replyStatus', () => {
  const bridged = { ...item([], false), reply_host: 'gitura mcp on devbox' }
  it('names the machine and where the response stands', () => {
    expect(replyStatus({ ...bridged, reply_state: 'queued' })).toBe('Waiting for devbox to collect your response…')
    expect(replyStatus({ ...bridged, reply_state: 'running' })).toBe('Running the reply command on devbox…')
    expect(replyStatus({ ...bridged, reply_state: 'stopping' })).toBe('Stopping the reply command on devbox…')
    expect(replyStatus(bridged)).toBe('')
  })
})
