import { setupWorker } from 'msw/browser'
import { handlers } from './handlers'

export const worker = setupWorker(...handlers)

export const mockWorkerUrl = `${import.meta.env.BASE_URL}mockServiceWorker.js`
let reconnecting: Promise<boolean> | undefined

export function reconnectMockWorker(): Promise<boolean> {
  if (reconnecting) return reconnecting

  const serviceWorker = navigator.serviceWorker
  const controller = serviceWorker?.controller
  if (controller?.scriptURL !== new URL(mockWorkerUrl, window.location.origin).href)
    return Promise.resolve(false)

  // Restarting the worker clears its active client IDs while the tab still holds demo data.
  reconnecting = new Promise<boolean>((resolve) => {
    const listeners = new AbortController()
    const finish = (connected: boolean) => {
      window.clearTimeout(timeout)
      listeners.abort()
      resolve(connected)
    }
    const timeout = window.setTimeout(() => finish(false), 2000)
    serviceWorker.addEventListener(
      'message',
      (event) => {
        if (event.source === controller && event.data?.type === 'MOCKING_ENABLED') finish(true)
      },
      { signal: listeners.signal },
    )
    try {
      controller.postMessage('MOCK_ACTIVATE')
    } catch {
      finish(false)
    }
  }).finally(() => {
    reconnecting = undefined
  })
  return reconnecting
}
