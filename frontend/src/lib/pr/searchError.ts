/** A failed pull request search, as shown to the user; rateLimitReset is when GitHub takes searches again, if it said. */
export function searchErrorText(error: string, rateLimitReset?: string | null): string {
  if (rateLimitReset) return `GitHub rate limit reached. Resets at ${new Date(rateLimitReset).toLocaleTimeString(undefined, { timeStyle: 'short' })}.`
  const e = error.toLowerCase()
  if (e.includes('rate limit exceeded')) return 'GitHub rate limit reached. Wait at least 1 minute, then try again.'
  if (e.includes('github service unavailable')) return 'GitHub is temporarily unavailable. This is usually transient.'
  return error
}
