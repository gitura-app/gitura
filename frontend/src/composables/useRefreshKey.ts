import { useShortcuts } from './useShortcuts'

/**
 * Runs `refresh` on the refresh shortcut while `active`, in place of the browser's reload, which would drop unsent text.
 * Every mounted page that is active refreshes, so a guided review and the pull request inside it both do.
 */
export function useRefreshKey(refresh: () => unknown, active?: () => boolean): void {
  useShortcuts({ refresh: (event) => (event.repeat ? undefined : refresh()) }, { active, overDialogs: true })
}
