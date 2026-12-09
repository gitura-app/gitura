import { ref } from 'vue'
import { OpenFolderPicker } from '@/bindings/gitura/internal/app/app'
import { serverMode } from './serverMode'

/** The open folder prompt that FolderPathDialog shows in server mode, where no native picker exists. */
export const folderPrompt = ref<{ title: string; path: string; resolve: (path: string) => void } | null>(null)

/** Asks for a folder on the machine gitura runs on; resolves to '' when cancelled. */
export function pickFolder(title: string, defaultDir: string): Promise<string> {
  if (!serverMode()) return OpenFolderPicker(title, defaultDir)
  folderPrompt.value?.resolve('')
  return new Promise((resolve) => (folderPrompt.value = { title, path: defaultDir, resolve }))
}
