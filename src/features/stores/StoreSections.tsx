import { Link } from 'react-router-dom'
import { currency, decimal, formatDate, formatDateTime, number } from '../../app/config/locale'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import type { Column } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, ErrorState, Select } from '../../components/ui/controls'
import { executionStatuses } from '../../contracts/operations'
import type { ListFilters, Page } from '../../contracts/workspace'
import { useCompanyQuery } from '../../hooks/use-company-query'
import type { CompanyScope } from '../../services/api/client'
import { operationsApi } from '../../services/api/operations'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership } from '../../stores/workspace'
import { statusLabels } from '../dashboard/labels'
import { PlanogramBadge } from '../dashboard/status'
import { StoreStatus } from './StoreFacts'
import { useState } from 'react'

const active = { active: 'Ativo', inactive: 'Inativo' }
const publicationStatuses = {
  scheduled: 'Agendada',
  active: 'Em execução',
  closed: 'Concluída',
} as const

export function ProgressCell({ value, label }: { value: number; label: string }) {
  return (
    <div className="progress-cell">
      <progress aria-label={label} max={100} value={value} />
      <span>{decimal.format(value)}%</span>
    </div>
  )
}

function StoreTable<T>({
  id,
  resource,
  label,
  statuses,
  get,
  columns,
  rowKey,
}: {
  id: string
  resource: string
  label: string
  statuses: Readonly<Record<string, string>>
  get: (
    scope: CompanyScope,
    id: string,
    filters: ListFilters,
    signal: AbortSignal,
  ) => Promise<Page<T>>
  columns: Column<T>[]
  rowKey: (row: T) => string
}) {
  const controls = useListControls()
  const query = useCompanyQuery(['store', id, resource, controls.filters], (scope, signal) =>
    get(scope, id, controls.filters, signal),
  )
  return (
    <PagedTable
      label={label}
      query={query}
      columns={columns}
      rowKey={rowKey}
      onPageChange={controls.setPage}
    >
      <ListToolbar controls={controls} options={statuses} />
    </PagedTable>
  )
}

export function StoreAssortment({ id }: { id: string }) {
  const [category, setCategory] = useState('')
  const controls = useListControls()
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const filters = { ...controls.filters, category }
  const query = useCompanyQuery(['store', id, 'assortment', filters], (scope, signal) =>
    operationsApi.storeAssortment(scope, id, filters, signal),
  )
  return (
    <PagedTable
      label="Sortimento da loja"
      query={query}
      onPageChange={controls.setPage}
      rowKey={(row) => row.productId}
      columns={[
        { title: 'SKU', cell: (row) => row.sku },
        {
          title: 'Produto',
          cell: (row) => (
            <Link className="record-link" to={`/produtos/${row.productId}`}>
              {row.name}
            </Link>
          ),
        },
        { title: 'Categoria', cell: (row) => row.category },
        { title: 'Estoque', cell: (row) => `${decimal.format(row.stock)} ${row.unit}` },
        { title: 'Preço', cell: (row) => currency.format(row.price) },
        { title: 'Situação', cell: (row) => <StoreStatus active={row.active} /> },
      ]}
    >
      <ListToolbar controls={controls} options={active}>
        <Select
          aria-label="Filtrar sortimento por categoria"
          value={category}
          onChange={(event) => {
            setCategory(event.target.value)
            controls.setPage(1)
          }}
        >
          <option value="">Todas as categorias</option>
          {context.data?.categories.map((option) => (
            <option key={option}>{option}</option>
          ))}
        </Select>
      </ListToolbar>
    </PagedTable>
  )
}

export function StorePlanograms({ id }: { id: string }) {
  return (
    <StoreTable
      id={id}
      resource="planograms"
      label="Planogramas da loja"
      statuses={statusLabels}
      get={(scope, storeId, filters, signal) =>
        workspaceApi.planograms({ ...scope, storeIds: [storeId] }, filters, signal)
      }
      rowKey={(row) => row.id}
      columns={[
        {
          title: 'Planograma',
          cell: (row) => (
            <Link className="record-link" to={`/planogramas/${row.id}`}>
              {row.name}
            </Link>
          ),
        },
        { title: 'Código', cell: (row) => row.code },
        { title: 'Categoria', cell: (row) => row.category },
        { title: 'Versão', cell: (row) => `v${row.version}` },
        { title: 'Status', cell: (row) => <PlanogramBadge status={row.status} /> },
        { title: 'Atualização', cell: (row) => formatDate(row.updatedAt) },
      ]}
    />
  )
}

export function StorePublications({ id }: { id: string }) {
  const canViewPlanograms = useMembership()?.permissions.includes('PLANOGRAM_VIEW')
  return (
    <StoreTable
      id={id}
      resource="publications"
      label="Histórico de publicações da loja"
      statuses={publicationStatuses}
      get={(scope, storeId, filters, signal) =>
        workspaceApi.publications({ ...scope, storeIds: [storeId] }, filters, signal)
      }
      rowKey={(row) => row.id}
      columns={[
        {
          title: 'Planograma',
          cell: (row) =>
            canViewPlanograms ? (
              <Link className="record-link" to={`/planogramas/${row.planogramId}`}>
                {row.planogram}
              </Link>
            ) : (
              row.planogram
            ),
        },
        { title: 'Versão', cell: (row) => `v${row.version}` },
        { title: 'Publicação', cell: (row) => formatDate(row.publishedAt) },
        { title: 'Prazo', cell: (row) => formatDate(row.dueAt) },
        {
          title: 'Status da publicação',
          cell: (row) => (
            <Badge tone={row.status === 'closed' ? 'green' : 'blue'}>
              {publicationStatuses[row.status]}
            </Badge>
          ),
        },
      ]}
    />
  )
}

export function StoreExecutions({ id }: { id: string }) {
  const canViewPlanograms = useMembership()?.permissions.includes('PLANOGRAM_VIEW')
  return (
    <StoreTable
      id={id}
      resource="executions"
      label="Execuções da loja"
      statuses={executionStatuses}
      get={operationsApi.storeExecutions}
      rowKey={(row) => row.id}
      columns={[
        {
          title: 'Planograma',
          cell: (row) =>
            canViewPlanograms ? (
              <Link className="record-link" to={`/planogramas/${row.planogramId}`}>
                {row.planogram}
              </Link>
            ) : (
              row.planogram
            ),
        },
        { title: 'Prazo', cell: (row) => formatDate(row.dueAt) },
        {
          title: 'Status',
          cell: (row) => (
            <Badge
              tone={row.status === 'done' ? 'green' : row.status === 'pending' ? 'amber' : 'blue'}
            >
              {executionStatuses[row.status]}
            </Badge>
          ),
        },
        {
          title: 'Avanço',
          cell: (row) => (
            <ProgressCell value={row.executionRate} label={`Execução de ${row.planogram}`} />
          ),
        },
        {
          title: 'Concluída em',
          cell: (row) => (row.completedAt ? formatDate(row.completedAt) : '—'),
        },
      ]}
    />
  )
}

export function StoreIndicatorPanel({ id }: { id: string }) {
  const query = useCompanyQuery(['store', id, 'indicators'], (scope, signal) =>
    operationsApi.storeIndicators(scope, id, signal),
  )
  if (query.isError) return <ErrorState error={query.error} retry={() => void query.refetch()} />
  if (!query.data) return <Busy />
  const detail = query.data
  const values = [
    ['SKUs ativos', number.format(detail.activeSkus)],
    ['Equipamentos ativos', number.format(detail.fixtures)],
    ['Planogramas vinculados', number.format(detail.linkedPlanograms)],
    ['Publicações', number.format(detail.publications)],
    ['Execuções em aberto', number.format(detail.pendingExecutions)],
    ['Execuções concluídas', number.format(detail.completedExecutions)],
    [
      'Taxa de conclusão',
      detail.executionRate === null ? 'Sem execuções' : `${decimal.format(detail.executionRate)}%`,
    ],
  ]
  return (
    <section className="panel detail-panel">
      <div className="panel-heading">
        <div>
          <h2>Indicadores da loja</h2>
          <p>
            Atualizados em{' '}
            <time dateTime={detail.updatedAt}>{formatDateTime(detail.updatedAt)}</time>
          </p>
        </div>
      </div>
      <dl className="detail-grid store-indicators">
        {values.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
