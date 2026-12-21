export const apiBase = (import.meta.env.VITE_API_BASE_URL || '/api').replace(/\/$/, '')
export const mocksEnabled = import.meta.env.DEV && import.meta.env.VITE_ENABLE_MOCKS !== 'false'
export const demoAutoStart = mocksEnabled && import.meta.env.VITE_DEMO_AUTO_START !== 'false'
