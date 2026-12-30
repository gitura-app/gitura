import { describe, expect, it } from 'vite-plus/test'
import { searchErrorText } from './searchError'

describe('searchErrorText', () => {
  it('says when a rate limit resets', () => {
    expect(searchErrorText('rate limit exceeded', '2026-01-01T00:10:00Z')).toMatch(/^GitHub rate limit reached\. Resets at .*10.*\.$/)
  })

  it('explains a rate limit without a reset time, and an outage', () => {
    expect(searchErrorText('secondary rate limit exceeded', '')).toBe('GitHub rate limit reached. Try again in a few minutes.')
    expect(searchErrorText('github service unavailable; please refresh shortly')).toContain('GitHub is temporarily unavailable.')
  })

  it('passes any other error through', () => {
    expect(searchErrorText('boom')).toBe('boom')
  })
})
