<script setup lang="ts">
import { ref } from 'vue'
import { toast } from 'vue-sonner'
import { errorMessage } from '@/lib/utils'
import { DeleteAccount } from '@/api/account'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { card, row } from './styles'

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
</template>
