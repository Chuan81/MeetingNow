import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'path'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    proxy: {
      '/api': {
        target: process.env.MEETINGNOW_DEV_API || 'http://127.0.0.1:8080',
        changeOrigin: false,
        ws: true,
      },
    },
  },
})
