import { defineConfig, loadEnv } from 'vite'
import type { UserConfig } from 'vite'
import type { InlineConfig } from 'vitest/node'
import react from '@vitejs/plugin-react'

export default defineConfig(({ command, mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  // Com os mocks desligados, o Vite repassa /api para a API Go (backend/). Assim
  // frontend e API ficam na mesma origem e o cookie de sessão funciona sem CORS.
  const useApi = env.VITE_ENABLE_MOCKS === 'false'
  const apiTarget = env.API_PROXY_TARGET || 'http://127.0.0.1:8080'
  const proxy = useApi ? { '/api': { target: apiTarget, changeOrigin: false } } : undefined

  return {
    plugins: [react()],
    publicDir: command === 'serve' ? 'mocks-public' : false,
    define:
      command === 'build'
        ? { 'import.meta.env.VITE_ENABLE_MOCKS': JSON.stringify('false') }
        : undefined,
    server: { proxy },
    preview: { proxy },
    test: {
      environment: 'jsdom',
      include: ['src/**/*.test.{ts,tsx}'],
      setupFiles: ['./src/tests/setup.ts'],
    },
  } satisfies UserConfig & { test: InlineConfig }
})
