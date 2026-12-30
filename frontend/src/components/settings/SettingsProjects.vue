<script lang="ts">
import { ref } from 'vue'
import { desktop } from '@/lib/platform/desktop'
import { errorMessage } from '@/lib/utils'

export function useSettingsProjects() {
  const projectDirs = ref<string[] | null>(null)
  const projectError = ref('')

  async function load(): Promise<void> {
    try {
      projectDirs.value = await (await desktop()).GetProjectDirs()
    } catch (e: unknown) {
      projectError.value = errorMessage(e)
    }
  }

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

  return { projectDirs, projectError, load, saveProjectDirs, handleAddProjectDir }
}

export type SettingsProjectsState = ReturnType<typeof useSettingsProjects>
</script>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { PageState } from '@/components/layout'
import { FolderGit2, Trash2 } from '@lucide/vue'
import { alarm, box, row, rowDelay, rows } from './styles'

const props = defineProps<{ state: SettingsProjectsState }>()
const { projectDirs, projectError, saveProjectDirs } = props.state
</script>

<template>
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
              title="Remove"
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
    <p v-if="projectError" class="text-xs text-danger" role="alert">{{ projectError }}</p>
  </Transition>
</template>
