import { create } from 'zustand'
import type { Membership, Session } from '../contracts/workspace'

interface WorkspaceState {
  session: Session | null
  phase: 'loading' | 'ready' | 'switching' | 'expired' | 'error'
  contextError: string
  storeIds: string[]
  collapsed: boolean
  setStores: (ids: string[]) => void
  toggleSidebar: () => void
}

export const useWorkspace = create<WorkspaceState>((set) => ({
  session: null,
  phase: 'loading',
  contextError: '',
  storeIds: [],
  collapsed: false,
  setStores: (storeIds) => set({ storeIds: [...new Set(storeIds)].sort() }),
  toggleSidebar: () => set((state) => ({ collapsed: !state.collapsed })),
}))

export const getMembership = (session: Session | null): Membership | undefined =>
  session?.companies.find((company) => company.id === session.activeCompanyId)

export const useMembership = () => useWorkspace((state) => getMembership(state.session))
