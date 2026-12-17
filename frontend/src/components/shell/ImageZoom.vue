<script setup lang="ts">
import { ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'

/** `svg` is a mermaid diagram, shown inline because an SVG drawn through <img> cannot load the images it links to. */
const zoomedImage = ref<{ src?: string; svg?: string; alt: string; origin: string } | null>(null)
// Separate from zoomedImage so the image stays rendered through the dialog's close animation.
const zoomOpen = ref(false)
// Linked images (badges, preview buttons) keep their link behaviour.
useEventListener(document, 'click', (event: MouseEvent) => {
  const target = event.target instanceof Element ? event.target : null
  const img = target?.closest<HTMLImageElement>('.markdown-body img')
  const diagram = target?.closest<SVGSVGElement>('.markdown-body .mermaid > svg')
  if (img && !img.closest('a[href]')) zoom(img, { src: img.currentSrc || img.src, alt: img.alt })
  else if (diagram && !diagram.closest('a[href]')) zoom(diagram, { svg: fullSizeDiagram(diagram), alt: 'Diagram' })
})

function zoom(from: Element, image: { src?: string; svg?: string; alt: string }): void {
  const box = from.getBoundingClientRect()
  // The dialog is centred in the window, so this origin makes it grow from the image that was clicked.
  const origin = `calc(50% + ${box.x + box.width / 2 - innerWidth / 2}px) calc(50% + ${box.y + box.height / 2 - innerHeight / 2}px)`
  zoomedImage.value = { ...image, origin }
  zoomOpen.value = true
}

/** The diagram's markup at its natural size; in the markdown body it is scaled down to the column. */
function fullSizeDiagram(svg: SVGSVGElement): string {
  const copy = svg.cloneNode(true) as SVGSVGElement
  const { width, height } = svg.viewBox.baseVal
  copy.setAttribute('width', String(width))
  copy.setAttribute('height', String(height))
  copy.style.maxWidth = ''
  return copy.outerHTML
}
</script>

<!-- Zooms a clicked image or mermaid diagram in any rendered markdown body. -->
<template>
  <Dialog v-model:open="zoomOpen">
    <DialogContent
      class="w-auto max-w-[95vw] sm:max-w-[95vw] p-0 border-0 bg-transparent shadow-none"
      :style="{ transformOrigin: zoomedImage?.origin }"
      :aria-describedby="undefined"
      @click="zoomOpen = false"
    >
      <DialogTitle class="sr-only">{{ zoomedImage?.alt || 'Image' }}</DialogTitle>
      <img v-if="zoomedImage?.src" :src="zoomedImage.src" :alt="zoomedImage.alt" class="max-h-[90vh] max-w-[95vw] object-contain cursor-zoom-out rounded-md" />
      <div
        v-else-if="zoomedImage?.svg"
        class="cursor-zoom-out rounded-md bg-background p-6 [&>svg]:h-auto [&>svg]:max-h-[calc(90vh-3rem)] [&>svg]:max-w-[calc(95vw-3rem)]"
        v-html="zoomedImage.svg"
      />
    </DialogContent>
  </Dialog>
</template>
