<script setup lang="ts">
import { cn } from '@/lib/utils'
import { rowTone } from '@/lib/listRow'
import { computed, reactive, ref, onMounted, watch } from 'vue'
import { serverBuild } from '@/lib/platform/serverBuild'
import { embedded } from '@/lib/platform/embedded'
import { Button } from '@/components/ui/button'
import { PageToolbar, SidePane } from '@/components/layout'
import { DialogTitle } from '@/components/ui/dialog'
import { loadIgnoredPRs } from '@/composables/useIgnoredPRs'
import { UserX, Terminal, Plus, ChevronLeft, Palette, Keyboard, RotateCcw, GitMerge, FileDiff, List, FolderGit2, CircleUser, Bot, Server, Bell, AppWindow } from '@lucide/vue'
import { usePush } from '@/composables/usePush'
import { TOGGLE_SECTIONS } from '@/composables/useToggles'
import { loadSystemFonts } from '@/composables/useAppearance'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { reducedMotion } from '@/components/motion/wow'
import SettingsAppearance from '@/components/settings/SettingsAppearance.vue'
import SettingsToggles from '@/components/settings/SettingsToggles.vue'
import SettingsNotifications from '@/components/settings/SettingsNotifications.vue'
import SettingsPRList from '@/components/settings/SettingsPRList.vue'
import SettingsCommenters, { useSettingsCommenters } from '@/components/settings/SettingsCommenters.vue'
import SettingsCommands, { useSettingsCommands } from '@/components/settings/SettingsCommands.vue'
import SettingsProjects, { useSettingsProjects } from '@/components/settings/SettingsProjects.vue'
import SettingsServer, { useSettingsServer } from '@/components/settings/SettingsServer.vue'
import SettingsAccount from '@/components/settings/SettingsAccount.vue'
import SettingsAgents, { useSettingsAgents } from '@/components/settings/SettingsAgents.vue'
import SettingsKeybindings, { useSettingsKeybindings } from '@/components/settings/SettingsKeybindings.vue'
import { fade } from '@/components/settings/styles'

const ALL_SECTIONS = [
  { value: 'appearance', label: 'Appearance', icon: Palette },
  { value: 'window', label: TOGGLE_SECTIONS.window, icon: AppWindow },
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
// Only the desktop follows a server, or has a window to close.
const DESKTOP_ONLY = ['window', 'commands', 'projects', 'server']
const onDesktop = !serverBuild()
const sections = onDesktop
  ? ALL_SECTIONS.filter((s) => s.value !== 'agents')
  : embedded()
    ? ALL_SECTIONS.filter((s) => s.value !== 'agents' && !DESKTOP_ONLY.includes(s.value))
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

// Ring bursts for a setting that was just saved; each count is the key of the ring it mounts.
const bursts = reactive<Record<string, number>>({})
function burst(key: string): void {
  if (!reducedMotion()) bursts[key] = (bursts[key] ?? 0) + 1
}

// Commands has its own tab content, with its toggles in it.
const toggleSections = (Object.keys(TOGGLE_SECTIONS) as (keyof typeof TOGGLE_SECTIONS)[]).filter((s) => s !== 'commands')

const push = onDesktop || embedded() ? null : usePush()

// Tab content remounts on every switch, so each tab's state lives here for as long as the dialog is open.
const commenters = useSettingsCommenters()
const commands = useSettingsCommands(burst)
const projects = useSettingsProjects()
const server = useSettingsServer()
const agents = useSettingsAgents()
const keybindings = useSettingsKeybindings(burst)

onMounted(async () => {
  void loadSystemFonts()
  void loadIgnoredPRs()
  await commenters.load()
  if (embedded()) return
  if (!onDesktop) return agents.loadSignIns()
  await commands.load()
  await projects.load()
  await server.loadServerLink()
})

// Each section's create/reset action sits in the header; hidden ones stay mounted so they crossfade in one cell.
const headerActions = computed(() => [
  { section: 'commenters', label: 'Add commenter', icon: Plus, run: () => (commenters.composingCommenter.value = true), hidden: commenters.composingCommenter.value },
  { section: 'commands', label: 'New command', icon: Plus, run: () => commands.openComposer(null), hidden: commands.composingCmd.value && !commands.editingCmd.value },
  { section: 'projects', label: 'Add folder', icon: Plus, run: projects.handleAddProjectDir, hidden: false },
  { section: 'keybindings', label: 'Restore defaults', icon: RotateCcw, run: keybindings.handleResetBindings, hidden: false },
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
          <SettingsAppearance />
        </TabsContent>

        <TabsContent v-for="key in toggleSections" :key="key" :value="key" class="space-y-3">
          <SettingsNotifications v-if="key === 'notifications'" :push="push" :bursts="bursts" @burst="burst" />
          <SettingsPRList v-else-if="key === 'prList'" :bursts="bursts" @burst="burst" />
          <SettingsToggles v-else :section="key" :bursts="bursts" @burst="burst" />
        </TabsContent>

        <TabsContent value="commenters" class="space-y-3">
          <SettingsCommenters :state="commenters" />
        </TabsContent>

        <TabsContent v-if="onDesktop" value="commands" class="space-y-3">
          <SettingsCommands :state="commands" :bursts="bursts" @burst="burst" />
        </TabsContent>

        <TabsContent v-if="onDesktop" value="projects" class="space-y-3">
          <SettingsProjects :state="projects" />
        </TabsContent>

        <TabsContent v-if="onDesktop" value="server" class="space-y-3">
          <SettingsServer :state="server" />
        </TabsContent>

        <TabsContent v-if="!onDesktop" value="account">
          <SettingsAccount />
        </TabsContent>

        <TabsContent value="agents" class="space-y-3">
          <SettingsAgents :state="agents" />
        </TabsContent>

        <TabsContent value="keybindings" class="space-y-3">
          <SettingsKeybindings :state="keybindings" :bursts="bursts" />
        </TabsContent>
      </div>
      </Transition>
      </div>
    </div>
  </Tabs>
</template>
