export const box = 'rounded-lg border border-border bg-card/40'
export const card = `${box} divide-y divide-border`
export const row = 'flex items-center gap-4 px-4 py-3'

export const fade = { enterActiveClass: 'animate-in fade-in-0', leaveActiveClass: 'animate-out fade-out-0 animation-duration-fast' }
export const alarm = { enterActiveClass: 'wow-shake', leaveActiveClass: fade.leaveActiveClass }
// List rows open and close their own height, so the card and the rows below glide with them.
const collapse = 'transition-[grid-template-rows,opacity]'
// Under the add row; capped so a row added to a long list springs in as its slot finishes opening, not later.
export const rowDelay = (index: number): number => Math.min(index + 1, 4)
export const rows = {
  enterActiveClass: `${collapse} duration-base`,
  enterFromClass: 'grid-rows-[0fr] opacity-0',
  enterToClass: 'grid-rows-[1fr]',
  leaveActiveClass: `${collapse} duration-fast pointer-events-none`,
  leaveFromClass: 'grid-rows-[1fr]',
  leaveToClass: 'grid-rows-[0fr] opacity-0',
}

export const ring = 'wow-ring pointer-events-none absolute inset-0 rounded-[inherit]'
