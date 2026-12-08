const KEY_LABELS: Record<string, string> = { ArrowLeft: '←', ArrowRight: '→', ArrowUp: '↑', ArrowDown: '↓', ' ': 'Space', Escape: 'Esc' }

/** How a stored key or key sequence reads on screen: arrows as glyphs, `g g` as `g g`. */
export function keyLabel(key: string): string {
  if (key.trim() && key.includes(' ')) return key.split(' ').map(keyLabel).join(' ')
  return KEY_LABELS[key] ?? key
}
