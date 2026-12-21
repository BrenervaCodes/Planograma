import { useCompanyQuery } from '../../hooks/use-company-query'
import { operationsApi } from '../../services/api/operations'

export function useFixtureGeometry(id: string) {
  return useCompanyQuery(
    ['fixture-geometry', id],
    (scope, signal) => operationsApi.fixtureGeometry(scope, id, signal),
    false,
  )
}
