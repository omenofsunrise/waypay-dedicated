import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
const proxy = Object.fromEntries(
  [
    '/sales',
    '/people',
    '/clients',
    '/documents',
    '/files',
    '/roles',
    '/rules',
    '/permissions',
    '/workspace',
    '/employees',
    '/extensions/api',
  ].map((path) => [path, 'http://127.0.0.1:8097']),
)
export default defineConfig({
  plugins: [
    react(),
    {
      name: 'waypay-local-demo',
      apply: 'serve',
      async transformIndexHtml(html, { server }) {
        // Never forward the demo owner's session on a network-facing server.
        const address = server?.httpServer?.address()
        if (!address || typeof address === 'string' ||
            !['127.0.0.1', '::1'].includes(address.address)) return html
        const response = await fetch('http://127.0.0.1:8097/', {
          redirect: 'error',
          signal: AbortSignal.timeout(3000),
        }).catch(() => null)
        if (!response?.ok) return html
        const meta = (await response.text()).match(/<meta name="waypay"[^>]*>/)?.[0]
        if (!meta?.includes('data-instance="waypay-demo"')) return html
        return html.replace('<meta name="waypay">', () => meta)
      },
    },
  ],
  server: { port: 5174, proxy, cors: false, headers: { 'Cache-Control': 'no-store' } },
  build: { assetsInlineLimit: 0 },
})
