import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig(({ command }) => ({
  plugins: [react()],
  publicDir: command === 'serve' ? 'mocks-public' : false,
  define:
    command === 'build'
      ? { 'import.meta.env.VITE_ENABLE_MOCKS': JSON.stringify('false') }
      : undefined,
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['./src/tests/setup.ts'],
  },
}))
