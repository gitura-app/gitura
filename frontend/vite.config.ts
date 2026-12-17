import path from 'node:path'
import { defineConfig, lazyPlugins } from 'vite-plus'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import wails from '@wailsio/runtime/plugins/vite'

// press/demo-server.sh points this at `gitura serve`, so the dev server fronts the server build.
const backend = process.env.GITURA_BACKEND

// https://vitejs.dev/config/
export default defineConfig({
  plugins: lazyPlugins(() => [vue(), tailwindcss(), wails('./src/bindings')]),
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
    },
  },
  server: {
    // Wails proxies to the dev server over IPv4 only; Vite's default `localhost` can bind just ::1.
    host: '127.0.0.1',
    // `wails3 dev` points the app at this port.
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
    proxy: backend
      ? { '^/(ui|auth|mcp|oauth|\\.well-known|__avatar|__markdown-image)(/|\\?|$)': { target: backend } }
      : undefined,
  },
})
