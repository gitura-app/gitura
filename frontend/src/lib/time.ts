/** A medium date with a short time in the viewer's locale, or '' for no date. */
export function formatDateTime(at: string): string {
  return at ? new Date(at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : ''
}

/** A short age for a list row: "just now", "20 min ago", "6 h ago", "3 d ago", then the date after 30 days. */
export function formatAge(at: string, now = Date.now()): string {
  const min = Math.round((now - new Date(at).getTime()) / 60_000)
  if (min < 1) return 'just now'
  if (min < 60) return `${min} min ago`
  if (min < 24 * 60) return `${Math.round(min / 60)} h ago`
  const days = Math.floor(min / (24 * 60))
  if (days <= 30) return `${days} d ago`
  const sameYear = new Date(at).getFullYear() === new Date(now).getFullYear()
  return new Date(at).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: sameYear ? undefined : 'numeric' })
}
