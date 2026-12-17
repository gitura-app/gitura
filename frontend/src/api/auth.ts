import { call } from '@/lib/platform/http'
import type * as model from '@/types/model'

/** Whether the user is signed in to GitHub, and as whom; a guest of the server build is not. */
export function GetAuthState(): Promise<model.AuthState> {
  return call('GET', '/auth/state')
}

/** Signs the user out: the server build ends the session, the desktop forgets the GitHub token. */
export function Logout(): Promise<void> {
  return call('POST', '/auth/logout')
}
