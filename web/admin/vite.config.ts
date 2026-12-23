import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const path = process.env.ADMIN_WEB_PATH ?? '/admin'
if (
  path !== '/' &&
  (!/^(?:\/[a-zA-Z0-9_-]+)+\/?$/.test(path) ||
    /^\/(admin-api|api|healthz|readyz)(\/|$)/.test(path))
) {
  throw new Error('Invalid ADMIN_WEB_PATH')
}

export default defineConfig({
  define: {
    'import.meta.env.VITE_BUILD_TIME': JSON.stringify(new Date().toISOString()),
  },
  base: path.replace(/\/?$/, '/'),
  plugins: [vue()],
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WEB_PORT || 5173),
    strictPort: true,
    proxy: {
      '^/admin-api/': {
        target: `http://127.0.0.1:${process.env.ADMIN_API_PORT || 8081}`,
      },
    },
  },
})
