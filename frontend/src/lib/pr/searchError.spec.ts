import { describe, expect, it } from 'vite-plus/test'
import { searchErrorText } from './searchError'

describe('searchErrorText', () => {
  it('says when a rate limit resets', () => {
    const reset = new Date(2026, 0, 1, 9, 10)
    const time = reset.toLocaleTimeString(undefined, { timeStyle: 'short' })
    expect(searchErrorText('rate limit exceeded', reset.toISOString())).toBe(`GitHub rate limit reached. Resets at ${time}.`)
  })

  it('explains a rate limit without a reset time, and an outage', () => {
    expect(searchErrorText('secondary rate limit exceeded', '')).toBe('GitHub rate limit reached. Wait at least 1 minute, then try again.')
    expect(searchErrorText('github service unavailable; please refresh shortly')).toContain('GitHub is temporarily unavailable.')
  })

  it('passes any other error through', () => {
    expect(searchErrorText('boom')).toBe('boom')
  })
})
