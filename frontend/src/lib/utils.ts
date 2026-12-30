import type { ClassValue } from 'clsx'
import { clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'

/**
 * Merges Tailwind CSS class names, resolving conflicts intelligently.
 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}

const rawMessage = (e: unknown) => (e instanceof Error ? e.message : String(e))

/**
 * What went wrong, to show the user: the message of a rejected call or other thrown value, without the code the backend
 * puts in front of it. Match on that code with hasErrorCode.
 */
export function errorMessage(e: unknown): string {
  return rawMessage(e)
    .replace(/^notfound:(\S.*)$/s, '$1 not found')
    .replace(/^not_found:\s*(command .*)$/s, '$1 not found')
    .replace(/^github:\s*/, 'GitHub: ')
    .replace(/^(?:auth|conflict|db|io|keyring|not_?found|runner|server|settings|validation):\s*/, '')
}

/** Whether the backend marked e with a code, such as "conflict: …". */
export function hasErrorCode(e: unknown, code: 'conflict' | 'notfound' | 'validation'): boolean {
  return rawMessage(e).includes(`${code}:`)
}
