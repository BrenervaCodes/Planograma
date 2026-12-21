import { queryClient } from '../../app/providers/session'
import type { ImportJob } from '../../contracts/imports'
import { useCompanyScope } from '../../hooks/use-company-query'
import { useWorkspace } from '../../stores/workspace'

export function useImportCache() {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  return {
    scope,
    remember(job: ImportJob) {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return false
      queryClient.setQueryData(['company', scope.companyId, 'imports', 'job', job.id, []], job)
      void queryClient.invalidateQueries({
        queryKey: ['company', scope.companyId, 'imports', 'history'],
      })
      return true
    },
  }
}

export function refreshImportedProducts(companyId: string) {
  void queryClient.invalidateQueries({
    queryKey: ['company', companyId],
    predicate: ({ queryKey }) =>
      queryKey[2] === 'products' ||
      queryKey[2] === 'product' ||
      queryKey[2] === 'editor-products' ||
      queryKey[2] === 'planogram-categories' ||
      queryKey[2] === 'context' ||
      queryKey[2] === 'categories' ||
      queryKey[2] === 'queries' ||
      queryKey[2] === 'dashboard' ||
      (queryKey[2] === 'store' && (queryKey[4] === 'assortment' || queryKey[4] === 'indicators')),
  })
}
