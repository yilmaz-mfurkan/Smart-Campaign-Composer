import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [vue()],
  server: {
    // A page and an API resource share the address /campaigns/{id}, so the browser
    // calls /api/... and the proxy removes the prefix. nginx has to do the same.
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8088',
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
    },
  },
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
})
