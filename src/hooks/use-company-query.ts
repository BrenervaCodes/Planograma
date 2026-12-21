import { useQuery } from '@tanstack/react-query'
import type { UseQueryOptions } from '@tanstack/react-query'
import type { CompanyScope } from '../services/api/client'
import { useWorkspace } from '../stores/workspace'

export function useCompanyScope(includeStores = true): CompanyScope {
  const companyId = useWorkspace((state) => state.session?.activeCompanyId) ?? ''
  const storeIds = useWorkspace((state) => state.storeIds)
  return { companyId, storeIds: includeStores ? storeIds : undefined }
}

export function useCompanyQuery<T>(
  key: readonly unknown[],
  query: (scope: CompanyScope, signal: AbortSignal) => Promise<T>,
  includeStores = true,
  refetchInterval?: UseQueryOptions<T>['refetchInterval'],
) {
  const scope = useCompanyScope(includeStores)
  return useQuery({
    queryKey: ['company', scope.companyId, ...key, scope.storeIds ?? []],
    queryFn: ({ signal }) => query(scope, signal),
    enabled: Boolean(scope.companyId),
    refetchInterval,
  })
}
