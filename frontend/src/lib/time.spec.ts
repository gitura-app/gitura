import { describe, it, expect } from 'vitest'
import { formatDateTime, formatShortTimestamp, formatTimestamp } from './time'

const at = new Date(2024, 0, 5, 9, 7).toISOString()

describe('time', () => {
  it('formats an empty date as empty', () => {
    expect(formatTimestamp('')).toBe('')
    expect(formatShortTimestamp('')).toBe('')
  })

  it('shows the year only where the format has one', () => {
    expect(formatTimestamp(at)).toContain('2024')
    expect(formatDateTime(at)).toContain('2024')
    expect(formatShortTimestamp(at)).not.toContain('2024')
  })

  it('shows the minutes', () => {
    for (const f of [formatTimestamp, formatShortTimestamp, formatDateTime]) expect(f(at)).toContain('07')
  })
})
