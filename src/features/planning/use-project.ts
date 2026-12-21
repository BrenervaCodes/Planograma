import { useCompanyQuery } from '../../hooks/use-company-query'
import { planningApi } from '../../services/api/planning'

export function useProject(id: string) {
  return useCompanyQuery(['project', id], (scope, signal) => planningApi.project(scope, id, signal))
}
