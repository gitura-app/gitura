let inProgram = false

/** Records, once at load, whether another program shows this page; see embedded. */
export function setEmbedded(value: boolean): void {
  inProgram = value
}

/**
 * Whether `gitura embed` serves the page to another program on the user's machine. `serverBuild()` is true there too, as
 * the page has no Wails runtime, but its user and preferences are the desktop's.
 */
export function embedded(): boolean {
  return inProgram
}
