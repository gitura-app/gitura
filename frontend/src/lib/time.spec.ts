import { describe, it, expect } from 'vite-plus/test'
import { formatDateTime, formatShortTimestamp, formatTimestamp } from './time'

const at = new Date(2024, 0, 5, 9, 7).toISOString()
// The formatters use the host locale, whose digits need not be Latin.
const year = new Intl.NumberFormat(undefined, { useGrouping: false }).format(2024)
const minutes = new Intl.NumberFormat(undefined, { minimumIntegerDigits: 2 }).format(7)

describe('time', () => {
  it('formats an empty date as empty', () => {
    expect(formatTimestamp('')).toBe('')
    expect(formatShortTimestamp('')).toBe('')
  })

  it('shows the year only where the format has one', () => {
    expect(formatTimestamp(at)).toContain(year)
    expect(formatDateTime(at)).toContain(year)
    expect(formatShortTimestamp(at)).not.toContain(year)
  })

  it('shows the minutes', () => {
    for (const f of [formatTimestamp, formatShortTimestamp, formatDateTime]) expect(f(at)).toContain(minutes)
  })
})
