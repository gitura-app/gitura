<script setup lang="ts">
import { cn, errorMessage } from '@/lib/utils'
import { rowTone } from '@/lib/listRow'
import { computed, reactive, ref, onMounted, watch } from 'vue'
import { toast } from 'vue-sonner'
import { GetIgnoredCommenters, AddIgnoredCommenter, RemoveIgnoredCommenter } from '@/api/preferences'
import { ListMCPSignIns, RevokeMCPSignIn } from '@/api/mcp'
import { serverBuild } from '@/lib/serverBuild'
import type { MCPSignIn } from '@/types/model'
import { desktop } from '@/lib/desktop'
import type * as model from '@/bindings/app/internal/model'
import { Button } from '@/components/ui/button'
import { PageState, PageToolbar, SidePane } from '@/components/layout'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { DeleteAccount } from '@/api/account'
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select'
import Reveal from '@/components/motion/Reveal.vue'
import { Switch } from '@/components/ui/switch'
import CommandComposer from '@/components/run/CommandComposer.vue'
import { loadIgnoredPRs, unignorePR, useIgnoredPRs } from '@/composables/useIgnoredPRs'
import { Trash2, EyeOff, UserX, Terminal, Plus, Pencil, ChevronDown, ChevronLeft, Palette, Keyboard, RotateCcw, GitMerge, FileDiff, List, FolderGit2, CircleUser, Bot, Server, Bell } from '@lucide/vue'
import { usePush } from '@/composables/usePush'
import { TOGGLES, TOGGLE_SECTIONS, setToggle, toggleLock, useToggles, type ToggleId } from '@/composables/useToggles'
import {
  useAppearance,
  setAppearance,
  appearanceOptions,
  loadSystemFonts,
  systemFontOptions,
  type AppearanceKey,
} from '@/composables/useAppearance'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { RUN_KINDS, commands, defaultCommands, loadDefaultCommands, type RunKind } from '@/composables/useCommands'
import { KEYBINDING_ACTIONS, SEQUENCE_WAIT, bindKey, keyFor, keyLabel, kindOf, setBinding, useKeybindings, type KeybindingAction } from '@/composables/useKeybindings'
import { reducedMotion } from '@/components/motion/wow'
import { createReusableTemplate } from '@vueuse/core'

const ALL_SECTIONS = [
  { value: 'appearance', label: 'Appearance', icon: Palette },
  { value: 'review', label: TOGGLE_SECTIONS.review, icon: GitMerge },
  { value: 'diff', label: TOGGLE_SECTIONS.diff, icon: FileDiff },
  { value: 'prList', label: TOGGLE_SECTIONS.prList, icon: List },
  { value: 'notifications', label: TOGGLE_SECTIONS.notifications, icon: Bell },
  { value: 'commenters', label: 'Ignored commenters', icon: UserX },
  { value: 'commands', label: 'Commands', icon: Terminal },
  { value: 'projects', label: 'Project folders', icon: FolderGit2 },
  { value: 'server', label: 'Server', icon: Server },
  { value: 'keybindings', label: 'Keybindings', icon: Keyboard },
  { value: 'agents', label: 'Agents', icon: Bot },
] as const
// Agents sign in over MCP only to the server build, and only it has accounts; the desktop's user is whoever runs it.
// Commands and project folders are the desktop's: the server build never runs anything or reads its disk for a user.
// Only the desktop follows a server.
const DESKTOP_ONLY = ['commands', 'projects', 'server']
const onDesktop = !serverBuild()
const sections = onDesktop
  ? ALL_SECTIONS.filter((s) => s.value !== 'agents')
  : [...ALL_SECTIONS.filter((s) => !DESKTOP_ONLY.includes(s.value)), { value: 'account', label: 'Account', icon: CircleUser } as const]
const section = ref<string>('appearance')
// On a phone the section list and a section's content take turns filling the dialog.
const sectionOpen = ref(false)
const sectionIndex = (value: string): number => sections.findIndex((s) => s.value === value)
// A section further down the nav comes up from below and one further up comes down from above.
const down = ref(true)
watch(section, (to, from) => {
  down.value = sectionIndex(to) > sectionIndex(from)
})
const turn = computed(() => ({
  enterActiveClass: `animate-in fade-in-0 zoom-in-90 ease-spring animation-duration-slower ${down.value ? 'slide-in-from-bottom-10' : 'slide-in-from-top-10'}`,
  leaveActiveClass: `pointer-events-none animate-out fade-out-0 zoom-out-90 animation-duration-fast ${down.value ? 'slide-out-to-top-6' : 'slide-out-to-bottom-6'}`,
}))

const box = 'rounded-lg border border-border bg-card/40'
const card = `${box} divide-y divide-border`
const row = 'flex items-center gap-4 px-4 py-3'

const fade = { enterActiveClass: 'animate-in fade-in-0', leaveActiveClass: 'animate-out fade-out-0 animation-duration-fast' }
const alarm = { enterActiveClass: 'wow-shake', leaveActiveClass: fade.leaveActiveClass }
// List rows open and close their own height, so the card and the rows below glide with them.
const collapse = 'transition-[grid-template-rows,opacity]'
// Under the add row; capped so a row added to a long list springs in as its slot finishes opening, not later.
const rowDelay = (index: number): number => Math.min(index + 1, 4)
const rows = {
  enterActiveClass: `${collapse} duration-base`,
  enterFromClass: 'grid-rows-[0fr] opacity-0',
  enterToClass: 'grid-rows-[1fr]',
  leaveActiveClass: `${collapse} duration-fast pointer-events-none`,
  leaveFromClass: 'grid-rows-[1fr]',
  leaveToClass: 'grid-rows-[0fr] opacity-0',
}

// Ring bursts for a setting that was just saved; each count is the key of the ring it mounts.
const bursts = reactive<Record<string, number>>({})
function burst(key: string): void {
  if (!reducedMotion()) bursts[key] = (bursts[key] ?? 0) + 1
}
const ring = 'wow-ring pointer-events-none absolute inset-0 rounded-[inherit]'

// ── Appearance ─────────────────────────────────────────────────────────────
const { appearance } = useAppearance()
const appearanceRows: { key: AppearanceKey; label: string; hint: string }[] = [
  { key: 'text_font', label: 'Text font', hint: 'Used for prose, comments and the interface.' },
  { key: 'code_font', label: 'Code font', hint: 'Used for diffs and code blocks.' },
  { key: 'text_size', label: 'Text size', hint: 'Base size for text across the app.' },
  { key: 'theme', label: 'Theme', hint: 'Also in the account menu.' },
]

// ── Toggles ────────────────────────────────────────────────────────────────
const { toggles } = useToggles()
type ToggleSection = keyof typeof TOGGLE_SECTIONS
// Commands and Keybindings have their own tab content, with their toggles in it.
const toggleSections = (Object.keys(TOGGLE_SECTIONS) as ToggleSection[]).filter((s) => s !== 'commands' && s !== 'keybindings')
// Only the desktop runs commands.
const sectionToggles = (key: ToggleSection) => TOGGLES.filter((t) => t.section === key && (onDesktop || t.id !== 'notify_run'))
const [DefineToggles, ReuseToggles] = createReusableTemplate<{ section: ToggleSection }>()

async function saveToggle(id: ToggleId, value: boolean): Promise<void> {
  await setToggle(id, value)
  // A failed save has put the old value back.
  if (toggles.value[id] === value) burst(id)
}

const { ignoredPRs } = useIgnoredPRs()

const push = onDesktop ? null : usePush()

// ── Ignored Commenters ─────────────────────────────────────────────────────
// null until loaded, so the empty state is never painted before the list arrives.
const commenters = ref<model.IgnoredCommenterDTO[] | null>(null)
const loadError = ref('')

const composingCommenter = ref(false)
const newLogin = ref('')
const addError = ref('')
const adding = ref(false)
const vFocus = { mounted: (el: HTMLElement) => el.focus() }

function closeCommenterInput(): void {
  composingCommenter.value = false
  newLogin.value = ''
  addError.value = ''
}

onMounted(async () => {
  void loadSystemFonts()
  void loadIgnoredPRs()
  try {
    commenters.value = await GetIgnoredCommenters()
  } catch (e: unknown) {
    loadError.value = errorMessage(e)
  }
  if (!onDesktop) return loadSignIns()
  try {
    commands.value = await (await desktop()).GetCommands()
  } catch (e: unknown) {
    loadCmdError.value = errorMessage(e)
  }
  await loadDefaultCommands()
  perKindOpen.value = overrideCount.value > 0
  try {
    projectDirs.value = await (await desktop()).GetProjectDirs()
  } catch (e: unknown) {
    projectError.value = errorMessage(e)
  }
  await loadServerLink()
})

// ── Project folders ────────────────────────────────────────────────────────
const projectDirs = ref<string[] | null>(null)
const projectError = ref('')

async function saveProjectDirs(dirs: string[]) {
  try {
    await (await desktop()).SetProjectDirs(dirs)
    projectDirs.value = dirs
    projectError.value = ''
  } catch (e: unknown) {
    projectError.value = errorMessage(e)
  }
}

async function handleAddProjectDir() {
  try {
    const dir = await (await desktop()).OpenFolderPicker('Select a folder with your projects', '')
    const dirs = projectDirs.value ?? []
    if (dir && !dirs.includes(dir)) await saveProjectDirs([...dirs, dir])
  } catch (e: unknown) {
    projectError.value = errorMessage(e)
  }
}

// ── Server ─────────────────────────────────────────────────────────────────
// null until loaded, so neither the address form nor the followed server is painted before it arrives.
const serverLink = ref<model.ServerLink | null>(null)
const serverURL = ref('')
const serverError = ref('')
const connecting = ref(false)
const disconnecting = ref(false)
// vue-tsc mistypes the rest of the template when a static attribute holds "https://".
const serverExample = 'e.g. https://gitura.example.com'
const withoutPrefix = (e: unknown) => errorMessage(e).replace(/^(validation|server|keyring):\s*/, '')

async function loadServerLink(): Promise<void> {
  try {
    serverLink.value = await (await desktop()).GetServerLink()
  } catch (e: unknown) {
    serverError.value = withoutPrefix(e)
  }
}

async function connectServer(url: string): Promise<void> {
  if (connecting.value) return
  if (!url.trim()) {
    serverError.value = 'Enter the server’s address.'
    return
  }
  connecting.value = true
  serverError.value = ''
  try {
    serverLink.value = await (await desktop()).ConnectServer(url.trim())
    serverURL.value = ''
    toast('Server connected.')
  } catch (e: unknown) {
    serverError.value = withoutPrefix(e)
  } finally {
    connecting.value = false
  }
}

async function disconnectServer(): Promise<void> {
  if (disconnecting.value) return
  disconnecting.value = true
  serverError.value = ''
  try {
    await (await desktop()).DisconnectServer()
  } catch (e: unknown) {
    serverError.value = withoutPrefix(e)
  }
  await loadServerLink()
  disconnecting.value = false
}

async function handleAdd() {
  const login = newLogin.value.trim()
  if (adding.value) return
  if (!login) {
    addError.value = 'Enter a GitHub username.'
    return
  }
  adding.value = true
  try {
    await AddIgnoredCommenter(login)
    commenters.value = await GetIgnoredCommenters()
    closeCommenterInput()
  } catch (e: unknown) {
    const msg = errorMessage(e)
    addError.value = msg.replace('validation:', '').trim() || 'Failed to add commenter.'
  } finally {
    adding.value = false
  }
}

async function handleRemove(login: string) {
  try {
    await RemoveIgnoredCommenter(login)
    commenters.value = await GetIgnoredCommenters()
  } catch {
    // ignore — list will be stale at worst
  }
}

// ── Agents ─────────────────────────────────────────────────────────────────
// null until loaded, so the empty state is never painted before the list arrives.
const signIns = ref<MCPSignIn[] | null>(null)
const signInError = ref('')
const origin = window.location.origin
const signInDate = (at: string) => new Date(at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

async function loadSignIns(): Promise<void> {
  try {
    signIns.value = await ListMCPSignIns()
    signInError.value = ''
  } catch (e: unknown) {
    signInError.value = errorMessage(e)
  }
}

async function handleRevokeSignIn(id: number): Promise<void> {
  try {
    await RevokeMCPSignIn(id)
  } catch (e: unknown) {
    signInError.value = errorMessage(e)
  }
  await loadSignIns()
}

// ── Keyboard ───────────────────────────────────────────────────────────────
const { bindings, reset: resetBindings } = useKeybindings()
const recording = ref<KeybindingAction | null>(null)
const bindError = ref('')

const SHORTCUT_GROUPS = [
  { label: 'Shortcuts', actions: KEYBINDING_ACTIONS.filter((a) => a.view !== 'Vim') },
  { label: 'Vim keys', actions: KEYBINDING_ACTIONS.filter((a) => a.view === 'Vim') },
]
// The first key of a sequence being recorded; the second must follow within SEQUENCE_WAIT or the first is bound alone.
const firstStep = ref('')
let stepTimer: ReturnType<typeof setTimeout> | undefined

// Counts recordings, so a save that answers after this one ended (or was restarted) leaves the current one alone.
let session = 0

function stopRecording(): void {
  clearTimeout(stepTimer)
  firstStep.value = ''
  recording.value = null
  session++
}

function startRecording(action: KeybindingAction): void {
  stopRecording()
  recording.value = action
  bindError.value = ''
}

function finishRecording(action: KeybindingAction, error: string | null, started: number): void {
  if (started !== session) return
  bindError.value = error ?? ''
  if (error) return
  stopRecording()
  burst(action)
}

async function onRecordKeydown(event: KeyboardEvent, action: KeybindingAction): Promise<void> {
  if (recording.value !== action || ['Shift', 'Control', 'Alt', 'Meta', 'Tab'].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  const started = session
  // Escape is the leave key's default, so there it binds; elsewhere it cancels.
  if (event.key === 'Escape' && kindOf(action) !== 'leave') {
    bindError.value = ''
    return stopRecording()
  }
  if (event.key === 'Backspace') return finishRecording(action, await setBinding(action, ''), started)
  if (kindOf(action) !== 'sequence') return finishRecording(action, await bindKey(action, event), started)
  const step = keyFor(action, event)
  if (typeof step !== 'string') {
    bindError.value = step.error
    return
  }
  clearTimeout(stepTimer)
  if (firstStep.value) {
    const first = firstStep.value
    firstStep.value = ''
    return finishRecording(action, await setBinding(action, `${first} ${step}`), started)
  }
  firstStep.value = step
  stepTimer = setTimeout(async () => {
    firstStep.value = ''
    finishRecording(action, await setBinding(action, step), started)
  }, SEQUENCE_WAIT)
}

async function handleResetBindings(): Promise<void> {
  bindError.value = (await resetBindings()) ?? ''
}

// ── Commands ───────────────────────────────────────────────────────────────
const loadCmdError = ref('')

const composingCmd = ref(false)
const editingCmd = ref<model.CommandDTO | null>(null)
const addCmdError = ref('')
// Bumped whenever the composer opens or closes, so a slow save only closes the session that started it.
let composerSession = 0

function openComposer(cmd: model.CommandDTO | null): void {
  composerSession++
  editingCmd.value = cmd
  composingCmd.value = true
  addCmdError.value = ''
}

function closeComposer(): void {
  composerSession++
  composingCmd.value = false
  editingCmd.value = null
  addCmdError.value = ''
}

// Command names are trimmed, so no command can be called this.
const INHERIT = ' '
const allDefaultName = computed(() => defaultCommands.value.all || commands.value?.[0]?.name || '')
const overrideCount = computed(() => RUN_KINDS.filter((k) => defaultCommands.value[k.id]).length)
const perKindOpen = ref(false)
const [DefineDefaultRow, ReuseDefaultRow] = createReusableTemplate<{ kind: 'all' | RunKind; label: string; hint: string }>()

async function handleSetDefault(kind: 'all' | RunKind, name: string): Promise<void> {
  try {
    await (await desktop()).SetDefaultCommand(kind, name)
    const next = { ...defaultCommands.value, [kind]: name }
    if (!name) delete next[kind]
    defaultCommands.value = next
    burst(`default:${kind}`)
  } catch (e: unknown) {
    toast.error('Could not save the default command: ' + errorMessage(e))
  }
}

async function saveCommand(cmd: model.CommandDTO): Promise<void> {
  const editing = editingCmd.value
  const session = composerSession
  try {
    commands.value = editing ? await (await desktop()).UpdateCommand(editing.name, cmd) : await (await desktop()).AddCommand(cmd)
    if (editing) void loadDefaultCommands()
    if (session === composerSession) closeComposer()
  } catch (e: unknown) {
    if (session !== composerSession) return
    const msg = errorMessage(e)
    addCmdError.value = msg.replace(/^(validation|not_found):/, '').trim() || 'Failed to save command.'
  }
}

async function handleRemoveCommand(name: string) {
  try {
    commands.value = await (await desktop()).RemoveCommand(name)
    if (editingCmd.value?.name === name) closeComposer()
    void loadDefaultCommands()
  } catch {
    // ignore
  }
}

const deleteOpen = ref(false)
const deleting = ref(false)

async function deleteAccount() {
  deleting.value = true
  try {
    await DeleteAccount()
    // The session is gone, so a fresh load opens the sign-in page.
    window.location.assign('/')
  } catch (e) {
    deleting.value = false
    toast.error(errorMessage(e))
  }
}

// Each section's create/reset action sits in the header; hidden ones stay mounted so they crossfade in one cell.
const headerActions = computed(() => [
  { section: 'commenters', label: 'Add commenter', icon: Plus, run: () => (composingCommenter.value = true), hidden: composingCommenter.value },
  { section: 'commands', label: 'New command', icon: Plus, run: () => openComposer(null), hidden: composingCmd.value && !editingCmd.value },
  { section: 'projects', label: 'Add folder', icon: Plus, run: handleAddProjectDir, hidden: false },
  { section: 'keybindings', label: 'Restore defaults', icon: RotateCcw, run: handleResetBindings, hidden: false },
])
</script>

<template>
  <Tabs v-model="section" orientation="vertical" class="h-full min-h-0 w-full flex-row gap-0">
    <SidePane as="nav" aria-label="Settings sections" :style="{ width: '12rem' }" :mobile-hidden="sectionOpen">
      <PageToolbar class="pr-12 font-medium md:hidden">Settings</PageToolbar>
      <TabsList class="isolate h-full w-full flex-col items-stretch justify-start gap-0.5 overflow-hidden rounded-none bg-transparent p-2 *:data-[slot=tabs-indicator]:bg-accent *:data-[slot=tabs-indicator]:shadow-none">
        <TabsTrigger
          v-for="(s, i) in sections"
          :key="s.value"
          :value="s.value"
          :class="cn('wow-rise h-8 flex-none max-md:h-10 justify-start gap-2 px-2 font-normal text-muted-foreground transition-none hover:text-foreground data-[state=active]:text-foreground', rowTone())"
          :style="{ '--i': i }"
          @click="sectionOpen = true"
        >
          <component :is="s.icon" aria-hidden="true" />
          {{ s.label }}
        </TabsTrigger>
      </TabsList>
    </SidePane>

    <div class="flex min-w-0 flex-1 flex-col" :class="!sectionOpen && 'max-md:hidden'">
      <!-- pr-12 leaves room for the dialog's close button. -->
      <PageToolbar class="pr-12">
        <Button variant="ghost" size="icon-xs" class="md:hidden" aria-label="Back to settings" @click="sectionOpen = false">
          <ChevronLeft aria-hidden="true" />
        </Button>
        <DialogTitle class="text-xs font-normal text-muted-foreground max-md:sr-only">Settings</DialogTitle>
        <span class="text-muted-foreground max-md:hidden" aria-hidden="true">/</span>
        <span class="grid font-medium">
          <Transition v-bind="fade">
            <span :key="section" class="col-start-1 row-start-1 justify-self-start">{{ sections.find((s) => s.value === section)?.label }}</span>
          </Transition>
        </span>
        <span class="ml-auto grid justify-items-end *:col-start-1 *:row-start-1">
          <Button
            v-for="a in headerActions"
            :key="a.section"
            variant="ghost"
            size="xs"
            class="transition-[opacity,visibility]"
            :class="(section !== a.section || a.hidden) && 'invisible opacity-0'"
            @click="a.run"
          >
            <component :is="a.icon" class="size-3.5" aria-hidden="true" />
            {{ a.label }}
          </Button>
        </span>
      </PageToolbar>

      <div class="relative min-h-0 flex-1 overflow-hidden">
      <Transition v-bind="turn">
      <div :key="section" data-vim-pane class="absolute inset-0 overflow-y-auto overflow-x-hidden px-6 py-5 max-md:px-4">
        <TabsContent value="appearance">
          <div :class="card">
            <div v-for="(r, i) in appearanceRows" :key="r.key" :class="[row, 'wow-rise']" :style="{ '--i': i }">
              <div class="min-w-0 flex-1">
                <p :id="`appearance-${r.key}-label`" class="text-sm font-medium">{{ r.label }}</p>
                <p class="text-xs text-muted-foreground">{{ r.hint }}</p>
              </div>
              <Select :model-value="appearance[r.key]" @update:model-value="setAppearance(r.key, String($event))">
                <SelectTrigger :aria-labelledby="`appearance-${r.key}-label`" class="h-8 w-44">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="option in appearanceOptions[r.key]" :key="option.value" :value="option.value">
                    {{ option.label }}
                  </SelectItem>
                  <SelectGroup v-if="systemFontOptions(r.key).length">
                    <SelectLabel class="px-2 py-1.5 text-xs text-muted-foreground">Installed</SelectLabel>
                    <SelectItem v-for="option in systemFontOptions(r.key)" :key="option.value" :value="option.value">
                      {{ option.label }}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
            <div :class="[row, 'wow-rise']" :style="{ '--i': appearanceRows.length }">
              <div class="min-w-0 flex-1">
                <p id="appearance-effects-label" class="text-sm font-medium">Effects</p>
                <p class="text-xs text-muted-foreground">Springs, glows and confetti. Off keeps only quiet fades.</p>
              </div>
              <Switch
                :model-value="appearance.effects !== 'off'"
                aria-labelledby="appearance-effects-label"
                @update:model-value="setAppearance('effects', $event ? 'on' : 'off')"
              />
            </div>
          </div>
        </TabsContent>

        <DefineToggles v-slot="{ section: key }">
          <ul :class="card">
            <li v-for="(t, i) in sectionToggles(key)" :key="t.id" :class="[row, 'wow-rise']" :style="{ '--i': i }">
              <div class="min-w-0 flex-1">
                <p :id="`toggle-${t.id}-label`" class="text-sm font-medium">{{ t.label }}</p>
                <p class="grid text-xs text-muted-foreground">
                  <Transition v-bind="fade">
                    <span :key="toggleLock(t.id) || t.hint" class="col-start-1 row-start-1">{{ toggleLock(t.id) || t.hint }}</span>
                  </Transition>
                </p>
              </div>
              <span class="relative inline-flex shrink-0 rounded-full">
                <Switch
                  :model-value="toggles[t.id]"
                  :disabled="!!toggleLock(t.id)"
                  :aria-labelledby="`toggle-${t.id}-label`"
                  @update:model-value="saveToggle(t.id, $event)"
                />
                <span v-if="bursts[t.id]" :key="bursts[t.id]" :class="ring" aria-hidden="true" />
              </span>
            </li>
          </ul>
        </DefineToggles>

        <TabsContent v-for="key in toggleSections" :key="key" :value="key" class="space-y-3">
          <div v-if="key === 'notifications' && push" :class="card">
            <div :class="[row, 'wow-rise']">
              <div class="min-w-0 flex-1">
                <p id="push-label" class="text-sm font-medium">This browser</p>
                <p class="text-xs text-muted-foreground">{{ push.blocked.value || 'Shows notifications here while no gitura tab is in view.' }}</p>
              </div>
              <Switch :model-value="push.on.value" :disabled="push.disabled.value" aria-labelledby="push-label" @update:model-value="push.setPush($event)" />
            </div>
          </div>
          <ReuseToggles :section="key" />
          <template v-if="key === 'prList'">
            <p class="pt-3 text-xs text-muted-foreground">
              The pull request list hides these repositories and pull requests. To add one, open the ignore menu on its row in the list.
            </p>
            <TransitionGroup tag="ul" v-bind="rows" :class="card" aria-label="Ignored pull requests list">
              <li v-if="ignoredPRs.length === 0" key="empty" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <PageState :icon="EyeOff">No ignored repositories or pull requests.</PageState>
                </div>
              </li>
              <li v-for="(entry, i) in ignoredPRs" :key="`item:${entry}`" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
                    <span class="min-w-0 flex-1 font-mono text-sm break-all">{{ entry }}</span>
                    <Button
                      variant="ghost"
                      size="icon-2xs"
                      class="text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
                      :aria-label="`Show ${entry} in the list again`"
                      @click="unignorePR(entry)"
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </li>
            </TransitionGroup>
          </template>
        </TabsContent>

        <TabsContent value="commenters" class="space-y-3">
          <p class="text-xs text-muted-foreground">
            Comments from these GitHub usernames are hidden in the review view.
          </p>
          <div :class="box">
            <Transition v-bind="rows">
              <div v-if="composingCommenter" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <div :class="[row, 'border-b border-border']">
                    <Input
                      v-focus
                      v-model="newLogin"
                      placeholder="GitHub username"
                      class="h-8 flex-1 text-sm"
                      aria-label="GitHub username to ignore"
                      @keydown.enter="handleAdd"
                    />
                    <Button variant="ghost" size="sm" :disabled="adding" @click="closeCommenterInput">Cancel</Button>
                    <Button size="sm" :disabled="!newLogin.trim()" aria-label="Add ignored commenter" @click="handleAdd">
                      Add
                    </Button>
                  </div>
                </div>
              </div>
            </Transition>
            <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Ignored commenters list">
              <li v-if="loadError" key="error" class="grid" role="alert">
                <div class="min-h-0 overflow-hidden">
                  <p class="px-4 py-3 text-xs text-destructive">{{ loadError }}</p>
                </div>
              </li>
              <li v-else-if="commenters?.length === 0" key="empty" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <PageState :icon="UserX">No ignored commenters.</PageState>
                </div>
              </li>
              <li v-for="(item, i) in loadError ? [] : commenters ?? []" :key="`item:${item.login}`" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
                    <span class="flex-1 font-mono text-sm">{{ item.login }}</span>
                    <Button
                      variant="ghost"
                      size="icon-2xs"
                      class="text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
                      :aria-label="`Remove ${item.login} from ignored commenters`"
                      @click="handleRemove(item.login)"
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </li>
            </TransitionGroup>
          </div>
          <Transition v-bind="alarm">
            <p v-if="addError" class="text-xs text-destructive" role="alert">{{ addError }}</p>
          </Transition>
        </TabsContent>

        <TabsContent v-if="onDesktop" value="commands" class="space-y-3">
          <p class="text-xs text-muted-foreground">
            CLI commands to run on a comment.
            <code v-pre class="rounded bg-muted px-1 font-mono">{{instructions}}</code>
            is its text; leave it out to pipe the text to stdin.
          </p>
          <div :class="box">
            <Transition v-bind="rows">
              <div v-if="composingCmd" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <CommandComposer
                    :key="editingCmd?.name ?? ':new'"
                    class="border-b border-border"
                    :editing="editingCmd"
                    :save="saveCommand"
                    @cancel="closeComposer"
                  />
                </div>
              </div>
            </Transition>
            <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Commands list">
              <li v-if="loadCmdError" key="error" class="grid" role="alert">
                <div class="min-h-0 overflow-hidden">
                  <p class="px-4 py-3 text-xs text-destructive">{{ loadCmdError }}</p>
                </div>
              </li>
              <li v-else-if="commands?.length === 0" key="empty" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <PageState :icon="Terminal">No commands configured.</PageState>
                </div>
              </li>
              <li v-for="(cmd, i) in loadCmdError ? [] : commands ?? []" :key="`item:${cmd.name}`" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <div :class="[row, 'group wow-rise py-2.5 transition-colors', editingCmd?.name === cmd.name && rowTone(true)]" :style="{ '--i': rowDelay(i) }">
                    <div class="min-w-0 flex-1">
                      <p class="text-sm font-medium">{{ cmd.name }}</p>
                      <p class="truncate font-mono text-xs text-muted-foreground">{{ cmd.command }}</p>
                    </div>
                    <Button
                      variant="ghost"
                      size="icon-2xs"
                      class="shrink-0 text-muted-foreground opacity-0 transition-opacity hover:text-foreground group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
                      :aria-label="`Edit command ${cmd.name}`"
                      title="Edit"
                      @click="openComposer(cmd)"
                    >
                      <Pencil class="size-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-2xs"
                      class="shrink-0 text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
                      :aria-label="`Remove command ${cmd.name}`"
                      @click="handleRemoveCommand(cmd.name)"
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </li>
            </TransitionGroup>
          </div>
          <Transition v-bind="alarm">
            <p v-if="addCmdError" class="text-xs text-destructive" role="alert">{{ addCmdError }}</p>
          </Transition>
          <DefineDefaultRow v-slot="{ kind, label, hint }">
            <div :class="cn(row, kind !== 'all' && 'py-2')">
              <p class="min-w-0 flex-1 text-sm" :class="kind === 'all' ? 'flex flex-col' : 'truncate'">
                <span :id="`default-${kind}-label`" class="font-medium">{{ label }}</span>
                <span v-if="hint" :id="`default-${kind}-hint`" class="text-xs text-muted-foreground" :class="kind !== 'all' && 'ml-2'">{{ hint }}</span>
              </p>
              <span class="relative inline-flex shrink-0 rounded-md">
                <Select
                  :model-value="defaultCommands[kind] || (kind === 'all' ? allDefaultName : INHERIT)"
                  @update:model-value="handleSetDefault(kind, $event === INHERIT ? '' : String($event))"
                >
                  <SelectTrigger
                    :aria-labelledby="`default-${kind}-label default-${kind}-value`"
                    :aria-describedby="hint ? `default-${kind}-hint` : undefined"
                    class="h-8 w-52"
                  >
                    <!-- Custom content: the item text would show "Same as all targets" instead of the command it resolves to. -->
                    <SelectValue :id="`default-${kind}-value`" :class="!defaultCommands[kind] && kind !== 'all' && 'text-muted-foreground'">
                      {{ defaultCommands[kind] || allDefaultName }}
                      <span v-if="!defaultCommands[kind] && kind !== 'all'" class="sr-only">(same as all targets)</span>
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-if="kind !== 'all'" :value="INHERIT">Same as all targets</SelectItem>
                    <SelectItem v-for="c in commands" :key="c.name" :value="c.name">{{ c.name }}</SelectItem>
                  </SelectContent>
                </Select>
                <span v-if="bursts[`default:${kind}`]" :key="bursts[`default:${kind}`]" :class="ring" aria-hidden="true" />
              </span>
            </div>
          </DefineDefaultRow>
          <div v-if="commands?.length" :class="[card, 'wow-rise']">
            <ReuseDefaultRow kind="all" label="Default command" hint="Fires unless a target below has its own" />
            <div>
              <button
                type="button"
                :class="cn(row, 'w-full py-2 text-left text-sm transition-colors', rowTone(), !perKindOpen && 'rounded-b-lg')"
                :aria-expanded="perKindOpen"
                aria-controls="per-target-defaults"
                @click="perKindOpen = !perKindOpen"
              >
                <span class="flex min-w-0 flex-1 flex-col">
                  <span class="font-medium">Customize per target</span>
                  <span class="text-xs text-muted-foreground">Pick a different command for some run buttons</span>
                </span>
                <span v-if="overrideCount" class="text-xs text-muted-foreground">{{ overrideCount }} set</span>
                <ChevronDown class="size-4 shrink-0 text-muted-foreground transition-transform duration-fast" :class="perKindOpen && 'rotate-180'" aria-hidden="true" />
              </button>
              <Reveal id="per-target-defaults" :open="perKindOpen" axis="y">
                <div class="divide-y divide-border border-t border-border">
                  <ReuseDefaultRow v-for="k in RUN_KINDS" :key="k.id" :kind="k.id" :label="k.label" :hint="k.hint" />
                </div>
              </Reveal>
            </div>
          </div>
          <ReuseToggles section="commands" />
        </TabsContent>

        <TabsContent v-if="onDesktop" value="projects" class="space-y-3">
          <p class="text-xs text-muted-foreground">
            When a pull request has no local path, gitura looks for its clone up to three levels deep in these
            folders, preferring a worktree on the PR's branch.
          </p>
          <div :class="box">
            <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Project folders list">
              <li v-if="projectDirs?.length === 0" key="empty" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <PageState :icon="FolderGit2">No project folders.</PageState>
                </div>
              </li>
              <li v-for="(dir, i) in projectDirs ?? []" :key="`dir:${dir}`" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
                    <span class="min-w-0 flex-1 truncate font-mono text-sm">{{ dir }}</span>
                    <Button
                      variant="ghost"
                      size="icon-2xs"
                      class="text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
                      :aria-label="`Remove ${dir} from project folders`"
                      @click="saveProjectDirs((projectDirs ?? []).filter((d) => d !== dir))"
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </li>
            </TransitionGroup>
          </div>
          <Transition v-bind="alarm">
            <p v-if="projectError" class="text-xs text-destructive" role="alert">{{ projectError }}</p>
          </Transition>
        </TabsContent>

        <TabsContent v-if="onDesktop" value="server" class="space-y-3">
          <p class="text-xs text-muted-foreground">
            Follow a gitura server to answer your inbox, guided reviews and design grills on any computer you use.
            While gitura follows one, it shows the server’s instead of this computer’s, and
            <code class="font-mono">gitura mcp</code> and <code class="font-mono">gitura inbox</code> on this
            computer relay to it, signed in with the app.
          </p>
          <div v-if="serverLink?.url" :class="card">
            <div :class="[row, 'wow-rise']">
              <div class="min-w-0 flex-1">
                <p class="truncate font-mono text-sm">{{ serverLink.url }}</p>
                <p class="text-xs text-muted-foreground">
                  {{ serverLink.signed_in ? 'Signed in.' : 'Signed out. Sign in again to see the server’s inbox, reviews and grills.' }}
                </p>
              </div>
              <Button v-if="!serverLink.signed_in" size="sm" :disabled="connecting || disconnecting" @click="connectServer(serverLink.url)">
                <BusyLabel :busy="connecting">Sign in again</BusyLabel>
              </Button>
              <Button variant="ghost" size="sm" :disabled="connecting || disconnecting" @click="disconnectServer">
                <BusyLabel :busy="disconnecting">Disconnect</BusyLabel>
              </Button>
            </div>
          </div>
          <form v-else-if="serverLink" :class="[box, row, 'wow-rise']" @submit.prevent="connectServer(serverURL)">
            <Input
              v-model="serverURL"
              type="url"
              aria-label="Server address"
              :placeholder="serverExample"
              class="flex-1"
              :disabled="connecting"
            />
            <Button type="submit" size="sm" :disabled="connecting"><BusyLabel :busy="connecting">Connect</BusyLabel></Button>
          </form>
          <Transition v-bind="fade">
            <p v-if="connecting" class="text-xs text-muted-foreground" role="status">
              Sign in on the page your browser opened. gitura waits up to 5 minutes.
            </p>
          </Transition>
          <Transition v-bind="alarm">
            <p v-if="serverError" class="text-xs text-destructive" role="alert">{{ serverError }}</p>
          </Transition>
        </TabsContent>

        <TabsContent v-if="!onDesktop" value="account">
          <div :class="card">
            <div :class="[row, 'wow-rise']">
              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium">Delete my account</p>
                <p class="text-xs text-muted-foreground">Deletes everything gitura keeps for you and revokes its access to your GitHub account.</p>
              </div>
              <Button variant="destructive" size="sm" @click="deleteOpen = true">Delete account</Button>
            </div>
          </div>
          <Dialog v-model:open="deleteOpen">
            <DialogContent class="max-w-sm max-md:max-w-[calc(100%-2rem)]">
              <DialogHeader>
                <DialogTitle>Delete your account?</DialogTitle>
                <DialogDescription>
                  This deletes your inbox, guided reviews, design grills, pull request review state and preferences. gitura
                  also revokes its access to your GitHub account and signs you out. You can't undo this.
                </DialogDescription>
              </DialogHeader>
              <DialogFooter>
                <Button variant="ghost" :disabled="deleting" @click="deleteOpen = false">Cancel</Button>
                <Button variant="destructive" :disabled="deleting" @click="deleteAccount"><BusyLabel :busy="deleting">Delete my account</BusyLabel></Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>
        </TabsContent>

        <TabsContent value="agents" class="space-y-3">
          <p class="text-xs text-muted-foreground">
            Agents you allowed to use gitura through MCP sign-in. Connect one to
            <code class="font-mono max-md:break-all">{{ origin }}/mcp</code>, or run
            <code class="font-mono max-md:break-all">gitura mcp --server {{ origin }}</code>
            on your computer. Signing an agent out stops its access at once.
          </p>
          <div :class="box">
            <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Signed-in agents">
              <li v-if="signIns?.length === 0" key="empty" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <PageState :icon="Bot">No agents signed in.</PageState>
                </div>
              </li>
              <li v-for="(s, i) in signIns ?? []" :key="`signin:${s.id}`" class="grid">
                <div class="min-h-0 overflow-hidden">
                  <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
                    <div class="min-w-0 flex-1">
                      <p class="truncate text-sm font-medium">{{ s.client_name }}</p>
                      <p class="text-xs text-muted-foreground">
                        Signed in {{ signInDate(s.created_at) }} ·
                        {{ s.last_used_at ? `last used ${signInDate(s.last_used_at)}` : 'not used yet' }}
                      </p>
                    </div>
                    <Button
                      variant="ghost"
                      size="icon-2xs"
                      class="text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
                      :aria-label="`Sign out ${s.client_name}`"
                      @click="handleRevokeSignIn(s.id)"
                    >
                      <Trash2 class="size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              </li>
            </TransitionGroup>
          </div>
          <Transition v-bind="alarm">
            <p v-if="signInError" class="text-xs text-destructive" role="alert">{{ signInError }}</p>
          </Transition>
        </TabsContent>

        <TabsContent value="keybindings" class="space-y-3">
          <p class="text-xs text-muted-foreground">Click a shortcut, then press the new key. Escape cancels; Backspace removes the shortcut.</p>
          <template v-for="(group, g) in SHORTCUT_GROUPS" :key="group.label">
          <div v-if="g > 0" class="space-y-3 pt-3">
            <ReuseToggles section="keybindings" />
            <p class="text-xs text-muted-foreground">Most take one key or two in a row, like g g. A shortcut above that uses the same key takes its place.</p>
          </div>
          <ul :class="[card, g > 0 && !toggles.vim_keys && 'opacity-50']" :aria-label="group.label">
            <li v-for="(action, i) in group.actions" :key="action.id" :class="[row, 'wow-rise py-2.5']" :style="{ '--i': Math.min(i, 8) }">
              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium">{{ action.label }}</p>
                <p v-if="action.view !== 'Vim'" class="text-xs text-muted-foreground">{{ action.view }}</p>
              </div>
              <Button
                variant="outline"
                size="xs"
                class="relative grid min-w-24 justify-items-center font-mono"
                :class="recording === action.id && 'wow-glow'"
                :aria-label="`Change shortcut for ${action.label}`"
                @click="startRecording(action.id)"
                @keydown="onRecordKeydown($event, action.id)"
                @blur="recording === action.id && stopRecording()"
              >
                <!-- Both labels share one cell, so the button keeps one width while they crossfade. -->
                <Transition v-bind="fade">
                  <span
                    :key="bindings[action.id]"
                    class="col-start-1 row-start-1 transition-[opacity,visibility] duration-fast"
                    :class="recording === action.id && 'invisible opacity-0'"
                  >{{ keyLabel(bindings[action.id]) || 'None' }}</span>
                </Transition>
                <span
                  class="col-start-1 row-start-1 transition-[opacity,visibility] duration-fast"
                  :class="recording !== action.id && 'invisible opacity-0'"
                >{{ recording === action.id && firstStep ? `${keyLabel(firstStep)} …` : 'Press a key…' }}</span>
                <span v-if="bursts[action.id]" :key="bursts[action.id]" :class="ring" aria-hidden="true" />
              </Button>
            </li>
          </ul>
          <Transition v-bind="alarm">
            <p v-if="bindError && (recording ? group.actions.some((a) => a.id === recording) : g === 0)" class="text-xs text-destructive" role="alert">{{ bindError }}</p>
          </Transition>
          </template>
        </TabsContent>
      </div>
      </Transition>
      </div>
    </div>
  </Tabs>
</template>
