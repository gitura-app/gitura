import { describe, expect, it } from 'vite-plus/test'

// Oxlint doesn't read .vue templates, so this checks the raw sources instead.
const sources = import.meta.glob<string>(['./**/*.{ts,vue}', '!./components/ui/**', '!./bindings/**', '!./**/*.spec.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
})
const palette =
  /\b(?:text|bg|border|ring|fill|stroke|from|to|via|outline|decoration|divide|shadow)-(?:red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|slate|gray|zinc|neutral|stone|taupe|mauve|mist|olive)-\d{2,3}\b/g

const allowed: Record<string, string[]> = {
  // The platforms' red for a window's close button.
  './components/shell/WindowControls.vue': ['bg-red-600'],
  // GitHub's purple for a merged PR, which no status token means.
  './components/pr/PRStateBadge.vue': ['bg-violet-500', 'text-violet-700', 'text-violet-300', 'border-violet-500'],
  // A hue per inbox source, telling sources apart rather than meaning a status.
  './lib/agents/inbox.ts': ['bg-sky-500', 'bg-amber-500', 'bg-violet-500', 'bg-emerald-500', 'bg-orange-500', 'bg-cyan-500', 'bg-lime-500', 'bg-indigo-400'],
}

describe('style', () => {
  it('colours with tokens, not Tailwind palette classes', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    const offenders = Object.entries(sources).flatMap(([path, code]) =>
      [...code.matchAll(palette)].map(([cls]) => cls).filter((cls) => !allowed[path]?.includes(cls)).map((cls) => `${path}: ${cls}`),
    )
    expect(offenders).toEqual([])
  })
})
