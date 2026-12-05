import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// Saat development, /api diteruskan ke backend Go (default :8080).
export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/api': process.env.API_TARGET || 'http://localhost:8080',
    },
  },
  build: {
    chunkSizeWarningLimit: 900,
  },
})
