import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    host: '0.0.0.0',
    port: 5173,
    proxy: {
      '/stocknest.auth.v1.AuthService': { target: 'http://127.0.0.1:8080' },
      '/stocknest.market.v1.MarketService': { target: 'http://127.0.0.1:8080' },
    },
  },
})
