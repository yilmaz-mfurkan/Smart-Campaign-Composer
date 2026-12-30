import vue from '@vitejs/plugin-vue'
import { loadEnv } from 'vite'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [vue()],
  server: {
    // Everything runs in Docker, where only nginx has a port. It removes the prefix
    // /api, so the dev server forwards the requests as they are.
    proxy: { '/api': loadEnv('', '.', 'APP_URL').APP_URL ?? 'http://127.0.0.1:8088' },
  },
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
})
