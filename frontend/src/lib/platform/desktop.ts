/**
 * The desktop window's Wails bindings, imported on first use. Importing them loads the Wails runtime, which a server
 * build's tab must never load: it has no Wails backend, and the runtime's import hooks the page's clicks and fetches
 * `/wails/*`. Never import the bindings or `@wailsio/runtime` statically outside these two functions (`import type` is fine).
 */
export const desktop = () => import('@/bindings/app/internal/app/desktop')

/** The Wails runtime, imported on first use; see desktop. */
export const wails = () => import('@wailsio/runtime')
