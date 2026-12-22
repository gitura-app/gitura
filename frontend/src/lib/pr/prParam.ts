import type { PRRef } from '@/types/pr'

/** The pull request `owner/repo#number` names, or null; the review view fills in the rest, and offers no merge until it knows the state. */
export function parsePR(name: string): PRRef | null {
  // Dot segments would lead a request path built from them to another route.
  const [, owner, repo, number] = /^(?!\.{1,2}\/)([\w.-]+)\/(?!\.{1,2}#)([\w.-]+)#(\d+)$/.exec(name) ?? []
  if (!owner || !repo || !number) return null
  return { owner, repo, number: Number(number), title: '', state: '' }
}

/** The pull request the page's address names as `?pr=owner/repo#number`, or null. */
export function prParam(search: string): PRRef | null {
  return parsePR(new URLSearchParams(search).get('pr') ?? '')
}
