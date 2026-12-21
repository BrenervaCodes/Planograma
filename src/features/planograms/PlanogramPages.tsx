import { Link, useLocation, useParams, useSearchParams } from 'react-router-dom'
import { ArrowLeft, ChevronRight, LayoutGrid, Plus } from 'lucide-react'
import { formatDate, formatDateTime } from '../../app/config/locale'
import { ListToolbar, Pagination } from '../../components/tables/list-tools'
import { useListControls } from '../../components/tables/use-list-controls'
import { Busy, EmptyState, ErrorState, Select } from '../../components/ui/controls'
import { draftViewPermissions } from '../../contracts/planning'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'
import { statusLabels } from '../dashboard/labels'
import { PlanogramBadge } from '../dashboard/status'
import { PlanogramActions } from './PlanogramActions'

export function PlanogramsPage() {
  const { state } = useLocation()
  const [params, setParams] = useSearchParams()
  const permissions = useMembership()?.permissions ?? []
  const selectedStores = useWorkspace((state) => state.storeIds)
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const stores =
    context.data?.stores.filter(
      (item) => !selectedStores.length || selectedStores.includes(item.id),
    ) ?? []
  const store = stores.find((item) => item.id === params.get('loja'))
  const canCreate =
    permissions.includes('PLANOGRAM_CREATE') &&
    draftViewPermissions.every((permission) => permissions.includes(permission))
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Planogramas</h1>
          <p>Selecione a loja para consultar ou criar planogramas.</p>
        </div>
        {canCreate && store?.active && (
          <Link
            to={`/planogramas/novo?loja=${encodeURIComponent(store.id)}`}
            className="button button--primary"
          >
            <Plus size={16} /> Novo planograma
          </Link>
        )}
      </div>
      {state?.message && (
        <p className="success" role="status">
          {state.message}
        </p>
      )}
      {context.isError ? (
        <ErrorState error={context.error} retry={() => void context.refetch()} />
      ) : !context.data ? (
        <Busy />
      ) : (
        <>
          <section className="panel detail-panel" aria-label="Seleção da loja">
            <div className="store-form">
              <label>
                Loja
                <Select
                  value={store?.id ?? ''}
                  onChange={(event) =>
                    setParams(event.target.value ? { loja: event.target.value } : {})
                  }
                >
                  <option value="">Selecione uma loja</option>
                  {stores.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name}
                      {item.active ? '' : ' (inativa)'}
                    </option>
                  ))}
                </Select>
              </label>
            </div>
          </section>
          {store ? (
            <PlanogramsForStore key={store.id} storeId={store.id} />
          ) : stores.length === 0 ? (
            <EmptyState>Nenhuma loja disponível neste contexto.</EmptyState>
          ) : null}
        </>
      )}
    </div>
  )
}

function PlanogramsForStore({ storeId }: { storeId: string }) {
  const controls = useListControls()
  const query = useCompanyQuery(
    ['planograms', 'store', storeId, controls.filters],
    (scope, signal) =>
      workspaceApi.planograms({ ...scope, storeIds: [storeId] }, controls.filters, signal),
  )
  return (
    <section className="panel list-panel" aria-label="Lista de planogramas">
      <ListToolbar controls={controls} options={statusLabels} />
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !query.data ? (
        <Busy />
      ) : (
        <>
          {query.data.items.length ? (
            <div className="table-scroll">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Planograma</th>
                    <th>Categoria</th>
                    <th>Versão</th>
                    <th>Status</th>
                    <th>Responsável</th>
                    <th>Atualização</th>
                    <th>
                      <span className="sr-only">Abrir</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {query.data.items.map((row) => (
                    <tr key={row.id}>
                      <td>
                        <div className="recent-name">
                          <span className="recent-icon">
                            <LayoutGrid size={16} />
                          </span>
                          <span>
                            <Link to={`${row.id}?loja=${encodeURIComponent(storeId)}`}>
                              {row.name}
                            </Link>
                            <small>{row.code}</small>
                          </span>
                        </div>
                      </td>
                      <td>{row.category}</td>
                      <td>v{row.version}</td>
                      <td>
                        <PlanogramBadge status={row.status} />
                      </td>
                      <td>{row.owner}</td>
                      <td>{formatDate(row.updatedAt)}</td>
                      <td>
                        <Link
                          to={`${row.id}?loja=${encodeURIComponent(storeId)}`}
                          className="table-action"
                          aria-label={`Abrir ${row.name}`}
                        >
                          <ChevronRight size={16} />
                        </Link>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState>Nenhum planograma encontrado nesta loja.</EmptyState>
          )}
          <Pagination result={query.data} change={controls.setPage} />
        </>
      )}
    </section>
  )
}

export function PlanogramPage() {
  const { id = '' } = useParams()
  const [params] = useSearchParams()
  const permissions = useMembership()?.permissions ?? []
  const query = useCompanyQuery(['planogram', id], (scope, signal) =>
    workspaceApi.planogram(scope, id, signal),
  )
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const record = query.data
  const requestedStore = params.get('loja') ?? ''
  const backStore = record?.storeIds.includes(requestedStore)
    ? requestedStore
    : record?.storeIds.length === 1
      ? record.storeIds[0]
      : undefined
  const back = backStore ? `/planogramas?loja=${encodeURIComponent(backStore)}` : '/planogramas'
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to={back}>
        <ArrowLeft size={15} /> Planogramas
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !record ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{record.name}</h1>
              <p>
                {record.code} · Versão {record.version}
              </p>
            </div>
            <PlanogramBadge status={record.status} />
            {(record.hasDocument ?? Boolean(record.projectId || record.latestApproval)) &&
              draftViewPermissions.every((permission) => permissions.includes(permission)) &&
              (!record.projectId || permissions.includes('PROJECT_VIEW')) && (
                <PlanogramActions
                  key={id}
                  planogram={record}
                  back={back}
                  canDuplicate={(storeId) =>
                    Boolean(
                      context.data?.stores.some((store) => store.id === storeId && store.active),
                    )
                  }
                />
              )}
          </div>
          <section className="panel detail-panel">
            <div className="panel-heading">
              <h2>Dados do planograma</h2>
            </div>
            <dl className="detail-grid">
              <div>
                <dt>Categoria</dt>
                <dd>{record.category}</dd>
              </div>
              <div>
                <dt>Responsável</dt>
                <dd>{record.owner}</dd>
              </div>
              <div>
                <dt>Atualização</dt>
                <dd>{formatDateTime(record.updatedAt)}</dd>
              </div>
              {record.projectId &&
                permissions.includes('PROJECT_VIEW') &&
                permissions.includes('STORE_VIEW') && (
                  <div>
                    <dt>Projeto</dt>
                    <dd>
                      <Link className="record-link" to={`/projetos/${record.projectId}`}>
                        Consultar projeto
                      </Link>
                    </dd>
                  </div>
                )}
            </dl>
          </section>
          {record.latestApproval?.status === 'returned' && (
            <section className="panel detail-panel">
              <div className="panel-heading">
                <h2>Ajustes solicitados</h2>
              </div>
              <p className="planning-review-note">{record.latestApproval.comment}</p>
            </section>
          )}
          <section className="panel detail-panel">
            <div className="panel-heading">
              <h2>Lojas vinculadas</h2>
            </div>
            {context.isError ? (
              <ErrorState error={context.error} retry={() => void context.refetch()} />
            ) : !context.data ? (
              <Busy />
            ) : (
              <ul className="detail-list">
                {context.data.stores
                  .filter((store) => record.storeIds.includes(store.id))
                  .map((store) => (
                    <li key={store.id}>
                      {store.name}{' '}
                      <small>
                        {store.city} – {store.state}
                      </small>
                    </li>
                  ))}
              </ul>
            )}
          </section>
        </>
      )}
    </div>
  )
}
