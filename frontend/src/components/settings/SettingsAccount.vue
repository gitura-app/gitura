<script setup lang="ts">
import { ref } from 'vue'
import { DeleteAccount } from '@/api/account'
import { Button } from '@/components/ui/button'
import ConfirmDialog from '@/components/shell/ConfirmDialog.vue'
import { card, row } from './styles'

const deleteOpen = ref(false)
async function deleteAccount(): Promise<void> {
  await DeleteAccount()
  // The session is gone, so a fresh load opens the sign-in page.
  window.location.assign('/')
}
</script>

<template>
  <div :class="card">
    <div :class="[row, 'wow-rise']">
      <div class="min-w-0 flex-1">
        <p class="text-sm font-medium">Delete my account</p>
        <p class="text-xs text-muted-foreground">Deletes everything gitura keeps for you and revokes its access to your GitHub account.</p>
      </div>
      <Button variant="destructive" size="sm" @click="deleteOpen = true">Delete account</Button>
    </div>
  </div>
  <ConfirmDialog v-model:open="deleteOpen" title="Delete your account?" confirm="Delete my account" :action="deleteAccount">
    This deletes your inbox, guided reviews, design grills, pull request review state and preferences. gitura
    also revokes its access to your GitHub account and signs you out. You can’t undo this.
  </ConfirmDialog>
</template>
