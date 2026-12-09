import { defineConfig } from 'vitest/config'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { paraglideVitePlugin } from '@inlang/paraglide-js'

// Keep in sync with the `i18n` script in package.json (used by svelte-check).
export const i18nStrategy = ['custom-user', 'custom-config', 'preferredLanguage', 'baseLocale'] as const

export default defineConfig(({ mode }) => ({
  base: '/',
  plugins: [
    svelte(),
    paraglideVitePlugin({
      project: './project.inlang',
      outdir: './src/paraglide',
      emitTsDeclarations: true,
      strategy: [...i18nStrategy],
    }),
  ],
  // Component tests mount Svelte components in jsdom: use the browser build.
  resolve: mode === 'test' ? { conditions: ['browser'] } : undefined,
  build: {
    outDir: 'dist',
    // dist/.placeholder must survive; scripts/clean-dist.mjs cleans instead.
    emptyOutDir: false,
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.ts'],
    setupFiles: ['src/test-setup.ts'],
  },
}))
