import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { ErrorState } from '../../components/ui/controls'
import { defaultQueryColumns, querySources } from '../../contracts/queries'
import type { QueryRequest, QuerySource } from '../../contracts/queries'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { queriesApi } from '../../services/api/queries'
import { useMembership } from '../../stores/workspace'
import { QueryFiltersForm } from './QueryFiltersForm'
import { QueryResults } from './QueryResults'

function defaultConfig(source: QuerySource): QueryRequest {
  return {
    source,
    columns: [...defaultQueryColumns[source]],
    filters: {},
    sort: { column: 'sku', direction: 'asc' },
    page: 1,
    pageSize: 10,
  }
}

function QueryWorkspace({
  config,
  change,
}: {
  config: QueryRequest
  change: (next: QueryRequest) => void
}) {
  const { source } = config
  const includeStores = source === 'assortment'
  const { storeIds } = useCompanyScope(includeStores)
  const options = useCompanyQuery(
    ['queries', 'options', source],
    (scope, signal) => queriesApi.options(scope, source, signal),
    includeStores,
  )
  const query = useCompanyQuery(
    ['queries', 'results', config],
    (scope, signal) => queriesApi.run(scope, config, signal),
    includeStores,
  )

  return (
    <>
      {options.isError && <ErrorState error={options.error} retry={() => void options.refetch()} />}
      <QueryFiltersForm
        source={source}
        initialFilters={config.filters}
        options={options.data}
        workspaceCount={storeIds?.length ?? 0}
        apply={(filters) => change({ ...config, filters, page: 1 })}
      />
      <QueryResults config={config} query={query} change={change} />
    </>
  )
}

export default function QueriesPage() {
  const [params] = useSearchParams()
  const membership = useMembership()
  const canViewAssortment = membership?.permissions.includes('STORE_VIEW')
  const source =
    canViewAssortment && params.get('fonte') === 'sortimento' ? 'assortment' : 'products'
  const [views, setViews] = useState(() => ({
    products: defaultConfig('products'),
    assortment: defaultConfig('assortment'),
  }))
  const tabs: QuerySource[] = canViewAssortment ? ['products', 'assortment'] : ['products']

  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Central de consultas</h1>
          <p>Explore produtos e sortimento com filtros e colunas personalizadas.</p>
        </div>
      </div>
      <nav className="detail-tabs" aria-label="Fontes da consulta">
        {tabs.map((tab) => (
          <Link
            className="detail-tab"
            key={tab}
            aria-current={tab === source ? 'page' : undefined}
            to={tab === 'assortment' ? '/consultas?fonte=sortimento' : '/consultas'}
          >
            {querySources[tab]}
          </Link>
        ))}
      </nav>
      <QueryWorkspace
        key={source}
        config={views[source]}
        change={(next) => setViews((current) => ({ ...current, [source]: next }))}
      />
    </div>
  )
}
