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
  staged: {
    '**/*.{ts,vue}': 'vp lint --no-error-on-unmatched-pattern',
    '../**/*.go': `sh -c 'out=$(gofmt -l "$@") || exit $?; echo "$out"; test -z "$out"' gofmt`,
  },
  fmt: {
    singleQuote: true,
    semi: false,
    printWidth: 120,
    ignorePatterns: ['src/bindings/**', 'src/types/model.ts', 'src/components/ui/**'],
  },
  lint: {
    ignorePatterns: ['dist/**', 'src/bindings/**', 'src/types/model.ts'],
    jsPlugins: [{ name: 'vite-plus', specifier: 'vite-plus/oxlint-plugin' }],
    categories: { correctness: 'error' },
    rules: {
      'vite-plus/prefer-vite-plus-imports': 'error',
      'typescript/no-explicit-any': 'error',
      'typescript/no-non-null-assertion': 'error',
      'typescript/ban-ts-comment': 'error',
      'eslint/no-unused-vars': 'error',
      // A value import loads the Wails runtime into a server build's tab; `import type` is erased.
      'eslint/no-restricted-imports': [
        'error',
        {
          paths: [{ name: '@wailsio/runtime', allowTypeImports: true, message: 'Import it through desktop.ts.' }],
          patterns: [
            {
              group: ['@/bindings/app/internal/app/*'],
              allowTypeImports: true,
              message: 'Import it through desktop.ts.',
            },
          ],
        },
      ],
    },
    overrides: [
      { files: ['src/lib/platform/desktop.ts', 'src/**/*.spec.ts'], rules: { 'eslint/no-restricted-imports': 'off' } },
    ],
  },
})
