import { call } from '@/lib/platform/http'

/** Deletes the signed-in user's account and all their data, revokes the server's GitHub token and signs them out. */
export function DeleteAccount(): Promise<void> {
  return call('DELETE', '/account')
}
