import { QueryClient } from '@tanstack/react-query'
import type { Session } from '../../contracts/workspace'
import { authApi } from '../../services/api/auth'
import { ApiError, setSessionExpiryHandler } from '../../services/api/client'
import { useWorkspace } from '../../stores/workspace'

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      retry: (count, error) =>
        count < 1 && (!(error instanceof ApiError) || error.status === 0 || error.status >= 500),
    },
  },
})

let revision = 0

export function acceptSession(session: Session | null, phase: 'ready' | 'expired' = 'ready') {
  revision += 1
  void queryClient.cancelQueries()
  queryClient.clear()
  useWorkspace.setState({ session, storeIds: [], phase, contextError: '' })
}

setSessionExpiryHandler(() => {
  acceptSession(null, 'expired')
})

export async function loadSession() {
  const current = ++revision
  useWorkspace.setState({ phase: 'loading' })
  try {
    const session = await authApi.session()
    if (current === revision) acceptSession(session)
  } catch (error) {
    if (current !== revision) return
    if (error instanceof ApiError && error.status === 401) acceptSession(null)
    else useWorkspace.setState({ phase: 'error' })
  }
}

export async function switchCompany(companyId: string) {
  const previous = useWorkspace.getState()
  if (previous.phase !== 'ready' || previous.session?.activeCompanyId === companyId) return
  const current = ++revision
  useWorkspace.setState({ phase: 'switching', storeIds: [], contextError: '' })
  await queryClient.cancelQueries({ queryKey: ['company'] })
  queryClient.clear()
  if (current !== revision) return
  try {
    const session = await authApi.switchCompany(companyId)
    if (current === revision) acceptSession(session)
  } catch (error) {
    if (current !== revision) return
    useWorkspace.setState({
      phase: 'ready',
      storeIds: previous.storeIds,
      contextError: error instanceof Error ? error.message : 'Falha ao trocar de empresa.',
    })
    throw error
  }
}

export async function logout() {
  await authApi.logout()
  acceptSession(null)
}
