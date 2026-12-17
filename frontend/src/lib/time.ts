/** A comment's date and time with the year, or '' for no date. */
export function formatTimestamp(iso: string): string {
  return iso ? new Date(iso).toLocaleString([], { year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : ''
}

/** A date and time without the year, or '' for no date. */
export function formatShortTimestamp(iso: string): string {
  return iso ? new Date(iso).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : ''
}

/** A medium date with a short time, in the viewer's locale. */
export function formatDateTime(at: string): string {
  return new Date(at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}
