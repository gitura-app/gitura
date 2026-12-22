import type * as model from '@/types/model'

/** What a PR's checks come to, in a line: the failures first, then what still runs, else that they passed. */
export function checksLabel(c: model.PRChecks): string {
  const running = c.pending ? `${c.pending} still running` : ''
  if (c.failed) return [`${c.failed} of ${c.total} ${c.total === 1 ? 'check' : 'checks'} failed`, running].filter(Boolean).join(', ')
  if (running) return `${c.pending} of ${c.total} ${c.total === 1 ? 'check' : 'checks'} still running`
  if (c.skipped) return `${c.passed} ${c.passed === 1 ? 'check' : 'checks'} passed, ${c.skipped} skipped`
  return c.total === 1 ? 'The check passed' : `All ${c.total} checks passed`
}
