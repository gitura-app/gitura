import { describe, expect, it } from 'vite-plus/test'
import { checksLabel } from './checks'

const checks = (c: object) => ({ state: '', total: 0, passed: 0, failed: 0, pending: 0, skipped: 0, failures: [], ...c })

describe('checksLabel', () => {
  it.each([
    [{ total: 5, passed: 3, failed: 2 }, '2 of 5 checks failed'],
    [{ total: 5, passed: 3, failed: 1, pending: 1 }, '1 of 5 checks failed, 1 still running'],
    [{ total: 4, passed: 1, pending: 3 }, '3 of 4 checks still running'],
    [{ total: 4, passed: 3, skipped: 1 }, '3 checks passed, 1 skipped'],
    [{ total: 4, passed: 4 }, 'All 4 checks passed'],
    [{ total: 1, passed: 1 }, 'The check passed'],
  ])('sums up %o', (c, label) => {
    expect(checksLabel(checks(c))).toBe(label)
  })
})
