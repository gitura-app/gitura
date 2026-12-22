/** The path `gitura embed` serves its page under, "/" and the key every request must carry; "" in every other build. */
export const BASE = /^\/[A-Z2-7]{26}(?=\/)/.exec(location.pathname)?.[0] ?? ''

/** The prefix of the JSON routes the backend answers the frontend on; keep in step with routes.UIPrefix. */
export const UI_PREFIX = BASE + '/ui'

/** An error body: the message keeps the backend's prefix (validation:, notfound:, …), which callers match on. */
interface ErrorBody {
  message?: string
}

/** A failed call: the backend's message, and the status it answered with. */
export class CallError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

/**
 * Calls a backend route under UI_PREFIX and returns its JSON, or undefined for a 204. A failed call throws a
 * CallError carrying the backend's message, as a rejected binding did.
 */
export async function call<T>(method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, headers: { Accept: 'application/json' }, credentials: 'same-origin' }
  if (body !== undefined) {
    init.body = JSON.stringify(body)
    init.headers = { ...init.headers, 'Content-Type': 'application/json' }
  }
  const res = await fetch(UI_PREFIX + path, init)
  if (!res.ok) {
    throw new CallError(await failure(res), res.status)
  }
  if (res.status === 204) {
    return undefined as T
  }
  return (await res.json()) as T
}

async function failure(res: Response): Promise<string> {
  try {
    const body = (await res.json()) as ErrorBody
    if (body.message) {
      return body.message
    }
  } catch {
    // Not JSON: fall through to the status.
  }
  return `${res.status} ${res.statusText}`
}

/** Encodes one path segment, such as an ID. */
export function seg(s: string): string {
  return encodeURIComponent(s)
}
