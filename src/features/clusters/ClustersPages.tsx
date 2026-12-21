import { useState } from 'react'
import { ArrowLeft, Pencil, Plus } from 'lucide-react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { formatDateTime, number } from '../../app/config/locale'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Busy, EmptyState, ErrorState, Select } from '../../components/ui/controls'
import { clusterBases } from '../../contracts/operations'
import type { Cluster } from '../../contracts/operations'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { operationsApi } from '../../services/api/operations'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership } from '../../stores/workspace'
import { statusLabels } from '../dashboard/labels'
import { PlanogramBadge } from '../dashboard/status'
import { StoreComparison } from '../stores/StoreFacts'
import { ClusterForm } from './ClusterForm'

export function ClustersPage() {
  const [basis, setBasis] = useState('')
  const controls = useListControls()
  const member = useMembership()
  const canCreate =
    member?.permissions.includes('CLUSTER_MANAGE') && member.permissions.includes('STORE_VIEW')
  const filters = { ...controls.filters, basis }
  const query = useCompanyQuery(
    ['clusters', filters],
    (scope, signal) => operationsApi.clusters(scope, filters, signal),
    false,
  )
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Clusters</h1>
          <p>Agrupe lojas com características em comum para planejar a exposição.</p>
        </div>
        {canCreate && (
          <Link className="button button--primary" to="/clusters/novo">
            <Plus size={16} /> Novo cluster
          </Link>
        )}
      </div>
      <PagedTable
        label="Lista de clusters"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        columns={[
          {
            title: 'Cluster',
            cell: (row) => (
              <>
                <Link className="record-link" to={`/clusters/${row.id}`}>
                  {row.name}
                </Link>
                {row.description && <small className="table-secondary">{row.description}</small>}
              </>
            ),
          },
          { title: 'Critério', cell: (row) => clusterBases[row.basis] },
          { title: 'Lojas vinculadas', cell: (row) => number.format(row.storeIds.length) },
          { title: 'Atualização', cell: (row) => formatDateTime(row.updatedAt) },
        ]}
      >
        <ListToolbar controls={controls}>
          <Select
            aria-label="Filtrar clusters por critério"
            value={basis}
            onChange={(event) => {
              setBasis(event.target.value)
              controls.setPage(1)
            }}
          >
            <option value="">Todos os critérios</option>
            {Object.entries(clusterBases).map(([key, label]) => (
              <option key={key} value={key}>
                {label}
              </option>
            ))}
          </Select>
        </ListToolbar>
      </PagedTable>
    </div>
  )
}

function ClusterPlanograms({ id }: { id: string }) {
  const controls = useListControls()
  const filters = { ...controls.filters, clusterId: id }
  const query = useCompanyQuery(
    ['clusters', id, 'planograms', filters],
    (scope, signal) => workspaceApi.planograms(scope, filters, signal),
    false,
  )
  return (
    <PagedTable
      label="Planogramas das lojas do cluster"
      query={query}
      rowKey={(row) => row.id}
      onPageChange={controls.setPage}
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
      ]}
    >
      <div className="panel-heading">
        <h2>Planogramas das lojas do cluster</h2>
      </div>
      <ListToolbar controls={controls} options={statusLabels} />
    </PagedTable>
  )
}

function ClusterStores({ cluster }: { cluster: Cluster }) {
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const ids = new Set(cluster.storeIds)
  const stores = context.data?.stores.filter((store) => ids.has(store.id)) ?? []
  return (
    <section className="panel detail-panel" aria-labelledby="cluster-members-title">
      <div className="panel-heading">
        <div>
          <h2 id="cluster-members-title">Lojas participantes</h2>
          <p>Compare localidade, formato e área de vendas das unidades.</p>
        </div>
      </div>
      <div className="cluster-members">
        {context.isError ? (
          <ErrorState error={context.error} retry={() => void context.refetch()} />
        ) : !context.data ? (
          <Busy />
        ) : stores.length ? (
          <StoreComparison stores={stores} />
        ) : (
          <EmptyState>Nenhuma loja vinculada ao cluster.</EmptyState>
        )}
      </div>
    </section>
  )
}

export function ClusterDetailPage() {
  const { id = '' } = useParams()
  const location = useLocation()
  const member = useMembership()
  const canViewStores = member?.permissions.includes('STORE_VIEW')
  const canEdit = canViewStores && member?.permissions.includes('CLUSTER_MANAGE')
  const canViewPlanograms = member?.permissions.includes('PLANOGRAM_VIEW')
  const query = useCompanyQuery(
    ['cluster', id],
    (scope, signal) => operationsApi.cluster(scope, id, signal),
    false,
  )
  const cluster = query.data
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/clusters">
        <ArrowLeft size={15} /> Clusters
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !cluster ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{cluster.name}</h1>
              <p>
                {clusterBases[cluster.basis]} · {number.format(cluster.storeIds.length)}{' '}
                {cluster.storeIds.length === 1 ? 'loja vinculada' : 'lojas vinculadas'}
              </p>
            </div>
            {canEdit && (
              <Link className="button button--primary" to={`/clusters/${id}/editar`}>
                <Pencil size={15} /> Editar cluster
              </Link>
            )}
          </div>
          {location.state?.clusterSaved && (
            <p className="success save-message" role="status">
              Cluster salvo com sucesso.
            </p>
          )}
          {cluster.description && (
            <section className="panel detail-panel record-notes">
              <h2>Descrição</h2>
              <p>{cluster.description}</p>
            </section>
          )}
          {canViewStores && <ClusterStores cluster={cluster} />}
          {canViewPlanograms && <ClusterPlanograms id={id} />}
        </>
      )}
    </div>
  )
}

export function NewClusterPage() {
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/clusters">
        <ArrowLeft size={15} /> Clusters
      </Link>
      <div className="page-heading">
        <div>
          <h1>Novo cluster</h1>
          <p>Defina o critério e selecione as lojas do grupo.</p>
        </div>
      </div>
      <ClusterForm />
    </div>
  )
}

export function EditClusterPage() {
  const { id = '' } = useParams()
  const query = useCompanyQuery(
    ['cluster', id],
    (scope, signal) => operationsApi.cluster(scope, id, signal),
    false,
  )
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to={`/clusters/${id}`}>
        <ArrowLeft size={15} /> Detalhes do cluster
      </Link>
      <div className="page-heading">
        <div>
          <h1>Editar cluster</h1>
          {query.data && <p>{query.data.name}</p>}
        </div>
      </div>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !query.data ? (
        <Busy />
      ) : (
        <ClusterForm
          key={`${id}-${query.data.revision}`}
          cluster={query.data}
          reload={() => void query.refetch()}
        />
      )}
    </div>
  )
}
