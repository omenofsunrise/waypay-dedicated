import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
const proxy = Object.fromEntries(
  [
    '/people',
    '/clients',
    '/documents',
    '/files',
    '/roles',
    '/permissions',
    '/workspace',
    '/employees',
    '/extensions/api',
  ].map((path) => [path, 'http://127.0.0.1:8097']),
)
export default defineConfig({
  plugins: [react()],
  server: { port: 5174, proxy },
  build: { assetsInlineLimit: 0 },
})
