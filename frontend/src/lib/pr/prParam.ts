import type { PRRef } from '@/types/pr'

/** The pull request `owner/repo#number` names, or null; the review view fills in the rest. */
export function parsePR(name: string): PRRef | null {
  const [, owner, repo, number] = /^([\w.-]+)\/([\w.-]+)#(\d+)$/.exec(name) ?? []
  if (!owner || !repo || !number) return null
  return { owner, repo, number: Number(number), title: '' }
}

/** The pull request the page's address names as `?pr=owner/repo#number`, or null. */
export function prParam(search: string): PRRef | null {
  return parsePR(new URLSearchParams(search).get('pr') ?? '')
}
