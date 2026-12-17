import {createApp} from 'vue'
import App from './App.vue'
import './style.css';
import 'vue-sonner/style.css'
import { applyAppearance, loadAppearance } from './composables/useAppearance'
import { loadToggles } from './composables/useToggles'
import { loadBuild, serverBuild } from './lib/platform/serverBuild'
import { wails } from './lib/platform/desktop'

// main.go asks for this where WebKitGTK runs without DMA-BUF: view transitions crash the page there (every caller falls back
// when the method is missing), and the `glass:` backdrop blurs are dropped.
if (new URLSearchParams(location.search).has('no-dmabuf')) {
  delete (Document.prototype as Partial<Document>).startViewTransition
  document.documentElement.dataset.dmabuf = 'off'
}

applyAppearance()
// Mount after the build, saved fonts and toggles are known so the UI doesn't re-flow and toggles start from their saved values,
// and, on the desktop, once the Wails runtime has loaded, so its drag regions and events work from the first frame.
const desktopRuntime = loadBuild().then(() => (serverBuild() ? undefined : wails()))
Promise.allSettled([loadAppearance(), loadToggles(), desktopRuntime]).finally(() => createApp(App).mount('#app'))
