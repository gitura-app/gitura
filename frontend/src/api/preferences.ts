import { call, seg } from '@/lib/platform/http'
import type * as model from '@/types/model'

/** The logins whose comments the user hides. */
export function GetIgnoredCommenters(): Promise<model.IgnoredCommenterDTO[]> {
  return call('GET', '/preferences/ignored-commenters')
}

/** Hides a login's comments. */
export function AddIgnoredCommenter(login: string): Promise<void> {
  return call('POST', '/preferences/ignored-commenters', { login })
}

/** Shows a login's comments again. */
export function RemoveIgnoredCommenter(login: string): Promise<void> {
  return call('DELETE', `/preferences/ignored-commenters/${seg(login)}`)
}

/** The repositories ("owner/repo") and pull requests ("owner/repo#12") the PR list hides. */
export function GetIgnoredPRs(): Promise<string[]> {
  return call('GET', '/preferences/ignored-prs')
}

/** Hides a repository or pull request from the PR list; returns the saved list. */
export function IgnorePR(entry: string): Promise<string[]> {
  return call('POST', '/preferences/ignored-prs', { entry })
}

/** Shows a repository or pull request in the PR list again; returns the saved list. */
export function UnignorePR(entry: string): Promise<string[]> {
  return call('DELETE', `/preferences/ignored-prs?entry=${encodeURIComponent(entry)}`)
}

/** The user's shortcut overrides, keyed by action id; null when there are none. */
export function GetKeybindings(): Promise<{ [_ in string]?: string } | null> {
  return call('GET', '/preferences/keybindings')
}

/** Replaces the user's shortcut overrides. */
export function SetKeybindings(bindings: { [_ in string]?: string }): Promise<void> {
  return call('PUT', '/preferences/keybindings', bindings)
}

/** The user's font, text size, theme and effects choices. */
export function GetAppearance(): Promise<model.AppearanceDTO> {
  return call('GET', '/preferences/appearance')
}

/** Replaces the user's appearance choices. */
export function SetAppearance(appearance: model.AppearanceDTO): Promise<void> {
  return call('PUT', '/preferences/appearance', appearance)
}

/** The user's on/off preferences, keyed by toggle id; null when there are none. */
export function GetToggles(): Promise<{ [_ in string]?: boolean } | null> {
  return call('GET', '/preferences/toggles')
}

/** Replaces the user's on/off preferences. */
export function SetToggles(toggles: { [_ in string]?: boolean }): Promise<void> {
  return call('PUT', '/preferences/toggles', toggles)
}
