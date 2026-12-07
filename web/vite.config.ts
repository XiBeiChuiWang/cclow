import { defineConfig } from 'vite'

export default defineConfig({
  server: {
    proxy: {
      '/admin/v1': process.env.CCLOW_UPSTREAM || process.env.AGENT_CORE_UPSTREAM || 'http://127.0.0.1:18080',
    },
  },
})
