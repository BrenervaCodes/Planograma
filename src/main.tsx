import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import '@fontsource-variable/inter/wght.css'
import './styles/tokens.css'
import './styles/base.css'
import './styles/workspace.css'
import './styles/dashboard.css'
import './styles/auth.css'
import './styles/operations.css'
import './styles/planning.css'
import { mocksEnabled } from './app/config/env'
import { loadSession, queryClient } from './app/providers/session'
import { AppRouter } from './app/router/AppRouter'
import { ErrorState } from './components/ui/controls'

const element = document.getElementById('root')
if (!element) throw new Error('Elemento raiz indisponível.')
const root = createRoot(element)

async function start() {
  if (import.meta.env.DEV && mocksEnabled) {
    const { mockWorkerUrl, worker } = await import('./mocks/browser')
    await worker.start({
      onUnhandledRequest: 'bypass',
      quiet: true,
      serviceWorker: { url: mockWorkerUrl },
    })
  }
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <AppRouter />
      </QueryClientProvider>
    </StrictMode>,
  )
  void loadSession()
}

void start().catch(() =>
  root.render(
    <ErrorState
      error={
        new Error(
          'O ambiente de demonstração não pôde iniciar. Verifique o suporte a Service Worker neste endereço.',
        )
      }
      retry={() => window.location.reload()}
    />,
  ),
)
