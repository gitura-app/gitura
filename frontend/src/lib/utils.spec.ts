import { describe, expect, it } from 'vite-plus/test'
import { errorMessage, hasErrorCode } from './utils'

describe('errorMessage', () => {
  it.each([
    ['validation: enter a login', 'enter a login'],
    ['conflict: this comment changed on GitHub', 'this comment changed on GitHub'],
    ['notfound:thread 12', 'thread 12 not found'],
    ['notfound: this review was deleted', 'this review was deleted'],
    ['not_found: command "fix"', 'command "fix" not found'],
    ['not_found: run "r1" is not in-flight', 'run "r1" is not in-flight'],
    ['settings: save: write refused', 'save: write refused'],
    ['github: 502', 'GitHub: 502'],
    ['github:conflict', 'GitHub: conflict'],
    ['Failed to fetch', 'Failed to fetch'],
    ['open https://example.com: refused', 'open https://example.com: refused'],
  ])('shows %s as %s', (raw, shown) => {
    expect(errorMessage(new Error(raw))).toBe(shown)
    expect(errorMessage(raw)).toBe(shown)
  })

  it('leaves the code to be matched on the error itself', () => {
    const err = new Error('github: submit: conflict: moved on')
    expect(hasErrorCode(err, 'conflict')).toBe(true)
    expect(hasErrorCode(err, 'notfound')).toBe(false)
  })
})
