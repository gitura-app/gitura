"""The sample repo's files: BASE is main, each PR lists the files its branch changes (None deletes one).

A `Gitlink` value pins a submodule to a commit of the UI kit repo (UI_COMMITS), which seed.py pushes first.
"""


class Gitlink:
    def __init__(self, commit: int):
        self.commit = commit  # index into UI_COMMITS


# The UI kit repo (`<repo>-ui`) trailhead vendors as a submodule: one commit per entry, files changed by each.
UI_COMMITS = [
    ("Initial UI kit", {
        "README.md": "# trailhead-ui\n\nShared tokens and components for trailhead.\n",
        "tokens.css": """:root {
  --surface: #ffffff;
  --muted: #6b7280;
  --accent: #2563eb;
  --radius: 8px;
}
""",
        "Button.vue": """<script setup lang="ts">
defineProps<{ disabled?: boolean }>()
</script>

<template>
  <button class="btn" :disabled="disabled"><slot /></button>
</template>

<style scoped>
.btn {
  padding: 0.5rem 1rem;
  border-radius: var(--radius);
  background: var(--accent);
  color: white;
}
</style>
""",
        "index.ts": "export { default as Button } from './Button.vue'\n",
    }),
    ("Add Card and a ghost button", {
        "tokens.css": """:root {
  --surface: #ffffff;
  --surface-raised: #f9fafb;
  --muted: #6b7280;
  --accent: #059669;
  --radius: 12px;
}
""",
        "Button.vue": """<script setup lang="ts">
defineProps<{ disabled?: boolean; variant?: 'solid' | 'ghost' }>()
</script>

<template>
  <button class="btn" :data-variant="variant ?? 'solid'" :disabled="disabled"><slot /></button>
</template>

<style scoped>
.btn {
  padding: 0.5rem 1rem;
  border-radius: var(--radius);
  background: var(--accent);
  color: white;
}
.btn[data-variant='ghost'] {
  background: transparent;
  color: var(--accent);
}
</style>
""",
        "Card.vue": """<template>
  <section class="card"><slot /></section>
</template>

<style scoped>
.card {
  padding: 1.25rem;
  border-radius: var(--radius);
  background: var(--surface-raised);
}
</style>
""",
        "index.ts": "export { default as Button } from './Button.vue'\nexport { default as Card } from './Card.vue'\n",
    }),
]

BASE = {
    "README.md": """# trailhead

Plan multi-day hikes: trips, stages and the distance between camps.

```sh
npm install
npm run dev
```
""",
    "package.json": """{
  "name": "trailhead",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "tsx watch src/server.ts",
    "test": "vitest run"
  },
  "dependencies": {
    "vue": "^3.5.0"
  },
  "devDependencies": {
    "tsx": "^4.19.0",
    "typescript": "^5.7.0",
    "vitest": "^3.0.0"
  }
}
""",
    "src/server.ts": """import { createServer } from 'node:http'
import { tripsRoute } from './routes/trips'

const port = Number(process.env.PORT ?? 3000)

const server = createServer(async (req, res) => {
  if (req.url?.startsWith('/api/trips')) {
    return tripsRoute(req, res)
  }
  res.writeHead(404).end()
})

server.listen(port, () => {
  console.log(`trailhead listening on :${port}`)
})
""",
    "src/routes/trips.ts": """import type { IncomingMessage, ServerResponse } from 'node:http'
import { listTrips, getTrip } from '../store/trips'

export async function tripsRoute(req: IncomingMessage, res: ServerResponse) {
  const id = req.url?.split('/')[3]
  const body = id ? await getTrip(id) : await listTrips()

  if (!body) {
    res.writeHead(404).end()
    return
  }
  res.writeHead(200, { 'content-type': 'application/json' })
  res.end(JSON.stringify(body))
}
""",
    "src/store/trips.ts": """import { readFile } from 'node:fs/promises'

export interface Stage {
  from: string
  to: string
  km: number
}

export interface Trip {
  id: string
  name: string
  stages: Stage[]
}

let cache: Trip[] | undefined

async function load(): Promise<Trip[]> {
  cache ??= JSON.parse(await readFile('data/trips.json', 'utf8'))
  return cache!
}

export async function listTrips(): Promise<Trip[]> {
  return load()
}

export async function getTrip(id: string): Promise<Trip | undefined> {
  return (await load()).find((t) => t.id === id)
}
""",
    "src/lib/geo.ts": """export interface Point {
  lat: number
  lon: number
}

const R = 6371

/** Great-circle distance in kilometres. */
export function distance(a: Point, b: Point): number {
  const dLat = rad(b.lat - a.lat)
  const dLon = rad(b.lon - a.lon)
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(rad(a.lat)) * Math.cos(rad(b.lat)) * Math.sin(dLon / 2) ** 2
  return 2 * R * Math.asin(Math.sqrt(h))
}

function rad(deg: number): number {
  return (deg * Math.PI) / 180
}

export function formatKm(km: number): string {
  return `${km.toFixed(1)} km`
}
""",
    "data/trips.json": """[
  {
    "id": "tmb",
    "name": "Tour du Mont Blanc",
    "stages": [
      { "from": "Les Houches", "to": "Les Contamines", "km": 16.2 },
      { "from": "Les Contamines", "to": "Les Chapieux", "km": 18.4 }
    ]
  },
  {
    "id": "whw",
    "name": "West Highland Way",
    "stages": [
      { "from": "Milngavie", "to": "Drymen", "km": 19.3 },
      { "from": "Drymen", "to": "Rowardennan", "km": 24.1 }
    ]
  }
]
""",
    "web/components/TripCard.vue": """<script setup lang="ts">
import type { Trip } from '../../src/store/trips'
import { formatKm } from '../../src/lib/geo'

const props = defineProps<{ trip: Trip }>()

const total = props.trip.stages.reduce((sum, s) => sum + s.km, 0)
</script>

<template>
  <article class="trip-card">
    <h2>{{ trip.name }}</h2>
    <p>{{ trip.stages.length }} stages · {{ formatKm(total) }}</p>
  </article>
</template>

<style scoped>
.trip-card {
  padding: 1rem;
  border: 1px solid #ddd;
}
</style>
""",
    "web/components/TripList.vue": """<script setup lang="ts">
import { ref, onMounted } from 'vue'
import type { Trip } from '../../src/store/trips'
import TripCard from './TripCard.vue'

const trips = ref<Trip[]>([])

onMounted(async () => {
  trips.value = await (await fetch('/api/trips')).json()
})
</script>

<template>
  <section>
    <TripCard v-for="trip in trips" :key="trip.id" :trip="trip" />
  </section>
</template>
""",
    "web/legacy.css": """.trip-card h2 {
  font-size: 1.25rem;
}
""",
    "tests/geo.test.ts": """import { describe, expect, it } from 'vitest'
import { distance, formatKm } from '../src/lib/geo'

describe('distance', () => {
  it('is zero for the same point', () => {
    expect(distance({ lat: 45.8, lon: 6.8 }, { lat: 45.8, lon: 6.8 })).toBe(0)
  })

  it('measures Chamonix to Courmayeur', () => {
    expect(distance({ lat: 45.92, lon: 6.87 }, { lat: 45.79, lon: 6.97 })).toBeCloseTo(16.4, 0)
  })
})

describe('formatKm', () => {
  it('keeps one decimal', () => {
    expect(formatKm(16.24)).toBe('16.2 km')
  })
})
""",
    # The org's CodeRabbit install would otherwise review every seeded PR and add threads the scenes count.
    ".coderabbit.yaml": """reviews:
  auto_review:
    enabled: false
  review_status: false
  high_level_summary: false
  poem: false
chat:
  auto_reply: false
""",
    ".github/workflows/coverage.yml": """name: coverage
on:
  pull_request:
  workflow_dispatch:
    inputs:
      pr:
        required: true
      sha:
        required: true
permissions:
  pull-requests: write
jobs:
  report:
    runs-on: ubuntu-latest
    steps:
      - run: |
          gh pr comment ${{ github.event.pull_request.number || inputs.pr }} --repo ${{ github.repository }} --body "### Coverage report

          | File | Lines | Branches |
          | --- | --- | --- |
          | src/lib/geo.ts | 92% | 80% |
          | src/store/trips.ts | 74% | 61% |

          _Generated for ${{ github.event.pull_request.head.sha || inputs.sha }}_"
        env:
          GH_TOKEN: ${{ github.token }}
""",
    ".gitmodules": """[submodule "vendor/ui"]
\tpath = vendor/ui
\turl = UI_URL
""",
    "vendor/ui": Gitlink(0),
}

RATE_LIMIT = """import type { IncomingMessage, ServerResponse } from 'node:http'

interface Bucket {
  tokens: number
  updated: number
}

const buckets = new Map<string, Bucket>()

export function rateLimit(limit: number, perMs: number) {
  return (req: IncomingMessage, res: ServerResponse): boolean => {
    const key = req.socket.remoteAddress ?? 'unknown'
    const now = Date.now()
    const b = buckets.get(key) ?? { tokens: limit, updated: now }

    b.tokens = Math.min(limit, b.tokens + ((now - b.updated) / perMs) * limit)
    b.updated = now

    if (b.tokens < 1) {
      res.writeHead(429, { 'retry-after': String(Math.ceil(perMs / 1000)) }).end()
      buckets.set(key, b)
      return false
    }

    b.tokens -= 1
    buckets.set(key, b)
    return true
  }
}
"""

STORE_IFACE = """import { readFile } from 'node:fs/promises'
import type { Trip } from './types'

export type { Stage, Trip } from './types'

export interface TripStore {
  list(): Promise<Trip[]>
  get(id: string): Promise<Trip | undefined>
}

export function fileStore(path = 'data/trips.json'): TripStore {
  let cache: Trip[] | undefined
  const load = async () => (cache ??= JSON.parse(await readFile(path, 'utf8')) as Trip[])

  return {
    list: load,
    get: async (id) => (await load()).find((t) => t.id === id),
  }
}

const store = fileStore()

export const listTrips = () => store.list()
export const getTrip = (id: string) => store.get(id)
"""

TYPES = """export interface Stage {
  from: string
  to: string
  km: number
}

export interface Trip {
  id: string
  name: string
  stages: Stage[]
}
"""

OFFLINE = """import type { Trip } from '../../src/store/types'

const KEY = 'trailhead:trips'

export function saveOffline(trips: Trip[]): void {
  localStorage.setItem(KEY, JSON.stringify({ at: Date.now(), trips }))
}

export function loadOffline(): Trip[] {
  const raw = localStorage.getItem(KEY)
  return raw ? JSON.parse(raw).trips : []
}
"""

SYNC = """import { saveOffline } from './offline'

export function syncOnReconnect(refresh: () => Promise<void>): () => void {
  const onOnline = async () => {
    await refresh()
  }
  window.addEventListener('online', onOnline)
  return () => window.removeEventListener('online', onOnline)
}

export { saveOffline }
"""

TRIP_LIST_OFFLINE = BASE["web/components/TripList.vue"].replace(
    """onMounted(async () => {
  trips.value = await (await fetch('/api/trips')).json()
})""",
    """onMounted(async () => {
  try {
    trips.value = await (await fetch('/api/trips')).json()
    saveOffline(trips.value)
  } catch {
    trips.value = loadOffline()
  }
})""",
).replace("import TripCard from './TripCard.vue'", "import TripCard from './TripCard.vue'\nimport { loadOffline, saveOffline } from '../lib/offline'")

TRIP_CARD_V2 = """<script setup lang="ts">
import { computed } from 'vue'
import type { Trip } from '../../src/store/trips'
import { formatKm } from '../../src/lib/geo'
import Badge from './Badge.vue'

const props = defineProps<{ trip: Trip; selected?: boolean }>()

const total = computed(() => props.trip.stages.reduce((sum, s) => sum + s.km, 0))
const longest = computed(() => Math.max(...props.trip.stages.map((s) => s.km)))
</script>

<template>
  <article class="trip-card" :class="{ selected }">
    <header>
      <h2>{{ trip.name }}</h2>
      <Badge v-if="longest > 20" tone="warn">Long stage</Badge>
    </header>
    <p class="meta">{{ trip.stages.length }} stages · {{ formatKm(total) }}</p>
    <ol class="stages">
      <li v-for="s in trip.stages" :key="s.from">{{ s.from }} → {{ s.to }}</li>
    </ol>
  </article>
</template>

<style scoped>
.trip-card {
  display: grid;
  gap: 0.5rem;
  padding: 1.25rem;
  border-radius: 12px;
  background: var(--surface);
}
.trip-card.selected {
  outline: 2px solid var(--accent);
}
header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.meta {
  color: var(--muted);
}
</style>
"""

BADGE = """<script setup lang="ts">
defineProps<{ tone?: 'info' | 'warn' }>()
</script>

<template>
  <span class="badge" :data-tone="tone ?? 'info'"><slot /></span>
</template>

<style scoped>
.badge {
  padding: 0.125rem 0.5rem;
  border-radius: 999px;
  font-size: 0.75rem;
}
.badge[data-tone='warn'] {
  background: #fde68a;
}
</style>
"""

GEO_UNITS = BASE["src/lib/geo.ts"].replace(
    """export function formatKm(km: number): string {
  return `${km.toFixed(1)} km`
}""",
    """export type Unit = 'km' | 'mi'

const KM_PER_MI = 1.609

export function formatDistance(km: number, unit: Unit = 'km'): string {
  const value = unit === 'mi' ? km / KM_PER_MI : km
  return `${value.toFixed(1)} ${unit}`
}

/** @deprecated use formatDistance */
export const formatKm = (km: number) => formatDistance(km)""",
)

TRIP_CARD_TEST = """import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import TripCard from '../web/components/TripCard.vue'

const trip = { id: 'tmb', name: 'Tour du Mont Blanc', stages: [{ from: 'Les Houches', to: 'Les Contamines', km: 16.2 }] }

describe('TripCard', () => {
  it('lists every stage', () => {
    expect(mount(TripCard, { props: { trip } }).findAll('li')).toHaveLength(1)
  })

  it('flags stages over 20 km', () => {
    const long = { ...trip, stages: [{ from: 'Drymen', to: 'Rowardennan', km: 24.1 }] }
    expect(mount(TripCard, { props: { trip: long } }).text()).toContain('Long stage')
  })
})
"""

BADGE_TEST = """import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import Badge from '../web/components/Badge.vue'

it('defaults to the info tone', () => {
  expect(mount(Badge).attributes('data-tone')).toBe('info')
})
"""

# The second commit on the units PR, pushed after the review so the comment on the toFixed line goes outdated.
GEO_UNITS_PRECISION = GEO_UNITS.replace(
    """export function formatDistance(km: number, unit: Unit = 'km'): string {
  const value = unit === 'mi' ? km / KM_PER_MI : km
  return `${value.toFixed(1)} ${unit}`
}""",
    """export function formatDistance(km: number, unit: Unit = 'km', digits = 1): string {
  const value = unit === 'mi' ? km / KM_PER_MI : km
  return `${value.toFixed(digits)} ${unit}`
}""",
)

# Uncommitted edits seed.py --local leaves in the local clone, for the local review.
LOCAL_EDITS = {
    "src/routes/trips.ts": BASE["src/routes/trips.ts"].replace(
        """  const id = req.url?.split('/')[3]
""",
        """  const id = req.url?.split('/')[3]
  if (id && !/^[a-z0-9-]+$/.test(id)) {
    res.writeHead(400).end()
    return
  }
""",
    ),
    "src/lib/geo.ts": BASE["src/lib/geo.ts"].replace(
        """function rad(deg: number): number {""",
        """/** Total length of a route through every point, in kilometres. */
export function routeLength(points: Point[]): number {
  return points.slice(1).reduce((sum, p, i) => sum + distance(points[i], p), 0)
}

function rad(deg: number): number {""",
    ),
}

# Each PR: branch, base branch, author ("owner" or "demo"), title, body, files.
PRS = [
    {
        "branch": "feat/rate-limit",
        "base": "main",
        "author": "owner",
        "title": "Rate-limit the trips API",
        "body": "Adds a token-bucket limiter in front of `/api/trips`: 60 requests a minute per client, `429` with `retry-after` beyond that.",
        "files": {
            "src/middleware/rateLimit.ts": RATE_LIMIT,
            "src/server.ts": BASE["src/server.ts"].replace(
                "import { tripsRoute } from './routes/trips'",
                "import { tripsRoute } from './routes/trips'\nimport { rateLimit } from './middleware/rateLimit'\n\nconst limit = rateLimit(60, 60_000)",
            ).replace(
                "  if (req.url?.startsWith('/api/trips')) {\n",
                "  if (req.url?.startsWith('/api/trips')) {\n    if (!limit(req, res)) return\n",
            ),
        },
    },
    {
        "branch": "refactor/trip-store",
        "base": "main",
        "author": "owner",
        "title": "Extract a TripStore interface",
        "body": "First of three: puts the file-backed store behind an interface so the offline cache can wrap it.",
        "files": {"src/store/types.ts": TYPES, "src/store/trips.ts": STORE_IFACE},
    },
    {
        "branch": "feat/offline-cache",
        "base": "refactor/trip-store",
        "author": "owner",
        "title": "Cache trips for offline use",
        "body": "Second of three, stacked on #STACK1. Keeps the last trip list in `localStorage` and falls back to it when the fetch fails.",
        "files": {"web/lib/offline.ts": OFFLINE, "web/components/TripList.vue": TRIP_LIST_OFFLINE},
    },
    {
        "branch": "feat/sync-on-reconnect",
        "base": "feat/offline-cache",
        "author": "owner",
        "title": "Refresh cached trips on reconnect",
        "body": "Last of three, stacked on #STACK2. Refetches when the browser comes back online.",
        "files": {"web/lib/sync.ts": SYNC},
    },
    {
        "branch": "feat/trip-card-redesign",
        "base": "main",
        "author": "owner",
        "title": "Redesign the trip card",
        "body": "New card layout with a stage list and a badge for long stages. Moves `TripList` into `web/views/` and drops the legacy stylesheet.",
        "files": {
            "web/components/TripCard.vue": TRIP_CARD_V2,
            "web/components/Badge.vue": BADGE,
            "web/components/TripList.vue": None,
            "web/views/TripList.vue": BASE["web/components/TripList.vue"].replace("from './TripCard.vue'", "from '../components/TripCard.vue'"),
            "web/legacy.css": None,
            "tests/TripCard.test.ts": TRIP_CARD_TEST,
            "tests/Badge.test.ts": BADGE_TEST,
        },
    },
    {
        "branch": "feat/distance-units",
        "base": "main",
        "author": "demo",
        "title": "Show distances in miles or kilometres",
        "body": "Adds `formatDistance(km, unit)` and keeps `formatKm` as a deprecated alias.",
        "files": {"src/lib/geo.ts": GEO_UNITS},
        # Pushed after the seeded review (see seed.py), so a comment on the old line shows as outdated.
        "followup": ("Let callers pick the precision", {"src/lib/geo.ts": GEO_UNITS_PRECISION}),
    },
    {
        "branch": "chore/bump-ui",
        "base": "main",
        "author": "owner",
        "title": "Bump trailhead-ui for the new card styles",
        "body": "Picks up trailhead-ui's `Card` component, the ghost button and the new accent colour.",
        "files": {"vendor/ui": Gitlink(1)},
    },
    {
        # Built from feat/distance-units before its follow-up lands; both rewrite the toFixed line, so it conflicts.
        "branch": "feat/round-distances",
        "base": "feat/distance-units",
        "author": "owner",
        "title": "Round distances to whole kilometres on trip cards",
        "body": "Totals like `34.6 km` read as false precision on a multi-day trip. `formatDistance` now rounds to the nearest whole unit.",
        "files": {
            "src/lib/geo.ts": GEO_UNITS.replace("${value.toFixed(1)} ${unit}", "${Math.round(value)} ${unit}"),
            "tests/geo.test.ts": BASE["tests/geo.test.ts"].replace(
                """  it('keeps one decimal', () => {
    expect(formatKm(16.24)).toBe('16.2 km')""",
                """  it('rounds to whole kilometres', () => {
    expect(formatKm(16.24)).toBe('16 km')""",
            ),
        },
    },
]
