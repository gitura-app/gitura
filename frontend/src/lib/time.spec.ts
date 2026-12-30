import { describe, it, expect } from 'vite-plus/test'
import { formatAge, formatDateTime } from './time'

const at = new Date(2024, 0, 5, 9, 7).toISOString()
// The formatters use the host locale, whose digits need not be Latin.
const year = new Intl.NumberFormat(undefined, { useGrouping: false }).format(2024)
const minutes = new Intl.NumberFormat(undefined, { minimumIntegerDigits: 2 }).format(7)

describe('time', () => {
  it('formats an empty date as empty', () => {
    expect(formatDateTime('')).toBe('')
  })

  it('shows the year', () => {
    expect(formatDateTime(at)).toContain(year)
  })

  it('shows the minutes', () => {
    expect(formatDateTime(at)).toContain(minutes)
  })

  it('shows an age up to 30 days, then the date, with its year once that is over', () => {
    const now = Date.parse('2026-12-07T12:00:00Z')
    expect(formatAge('2026-12-07T11:59:50Z', now)).toBe('just now')
    expect(formatAge('2026-12-07T11:40:00Z', now)).toBe('20 min ago')
    expect(formatAge('2026-12-07T06:00:00Z', now)).toBe('6 h ago')
    expect(formatAge('2026-12-04T06:00:00Z', now)).toBe('3 d ago')
    expect(formatAge('2026-06-04T06:00:00Z', now)).not.toMatch(/ago|2026/)
    expect(formatAge(at, now)).toContain(year)
  })
})
