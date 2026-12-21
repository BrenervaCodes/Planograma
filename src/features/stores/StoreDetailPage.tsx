import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { ArrowLeft, Pencil } from 'lucide-react'
import { number } from '../../app/config/locale'
import { Busy, Button, EmptyState, ErrorState } from '../../components/ui/controls'
import type { Permission, Store } from '../../contracts/workspace'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership } from '../../stores/workspace'
import { StoreComparison, StoreStatus } from './StoreFacts'
import { StoreForm } from './StoreForm'
import { StoreEquipment } from '../equipment/StoreEquipment'
import {
  StoreExecutions,
  StoreIndicatorPanel,
  StorePlanograms,
  StorePublications,
  StoreAssortment,
} from './StoreSections'

const sections = [
  { id: 'geral', label: 'Visão geral', permission: 'STORE_VIEW', Component: undefined },
  {
    id: 'equipamentos',
    label: 'Equipamentos',
    permission: 'FIXTURE_VIEW',
    Component: StoreEquipment,
  },
  { id: 'sortimento', label: 'Sortimento', permission: 'PRODUCT_VIEW', Component: StoreAssortment },
  {
    id: 'planogramas',
    label: 'Planogramas',
    permission: 'PLANOGRAM_VIEW',
    Component: StorePlanograms,
  },
  {
    id: 'publicacoes',
    label: 'Publicações',
    permission: 'PUBLICATION_VIEW',
    Component: StorePublications,
  },
  { id: 'execucoes', label: 'Execuções', permission: 'EXECUTION_VIEW', Component: StoreExecutions },
  {
    id: 'indicadores',
    label: 'Indicadores',
    permission: 'DASHBOARD_VIEW',
    Component: StoreIndicatorPanel,
  },
] satisfies {
  id: string
  label: string
  permission: Permission
  Component: React.ComponentType<{ id: string }> | undefined
}[]

function StoreOverview({ store }: { store: Store }) {
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const canView = useMembership()?.permissions.includes('CLUSTER_VIEW')
  const fields = [
    ['Código ERP', store.code],
    ['Bandeira', store.banner],
    ['Regional', store.region],
    ['Cidade e estado', `${store.city} · ${store.state}`],
    ['Formato', store.format],
    ['Área de vendas', `${number.format(store.salesArea)} m²`],
    ['Responsável', store.owner],
  ]
  const clusters =
    context.data?.clusters.filter((cluster) => store.clusterIds.includes(cluster.id)) ?? []
  return (
    <div className="record-detail-grid">
      <section className="panel detail-panel">
        <div className="panel-heading">
          <h2>Dados da loja</h2>
        </div>
        <dl className="detail-grid">
          {fields.map(([title, value]) => (
            <div key={title}>
              <dt>{title}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
        <div className="record-notes">
          <h3>Características comerciais</h3>
          <p>{store.notes || 'Nenhuma característica cadastrada.'}</p>
        </div>
      </section>
      <section className="panel detail-panel">
        <div className="panel-heading">
          <h2>Clusters vinculados</h2>
        </div>
        {context.isError ? (
          <ErrorState error={context.error} retry={() => void context.refetch()} />
        ) : !context.data ? (
          <Busy />
        ) : clusters.length ? (
          <ul className="detail-list">
            {clusters.map((cluster) => (
              <li key={cluster.id}>
                {canView ? (
                  <Link className="panel-link" to={`/clusters/${cluster.id}`}>
                    {cluster.name}
                  </Link>
                ) : (
                  cluster.name
                )}
              </li>
            ))}
          </ul>
        ) : (
          <EmptyState>Esta loja ainda não pertence a um cluster.</EmptyState>
        )}
      </section>
    </div>
  )
}

export default function StoreDetailPage() {
  const { id = '' } = useParams()
  const [params] = useSearchParams()
  const [editing, setEditing] = useState(false)
  const [message, setMessage] = useState('')
  const membership = useMembership()
  const canEdit = membership?.permissions.includes('STORE_MANAGE')
  const query = useCompanyQuery(['store', id], (scope, signal) =>
    workspaceApi.store(scope, id, signal),
  )
  const record = query.data
  const available = sections.filter((section) =>
    membership?.permissions.includes(section.permission),
  )
  const active = available.find((section) => section.id === params.get('aba')) ?? available[0]
  const tabs = available.filter(
    (section) =>
      section.id === active?.id || ['geral', 'equipamentos', 'planogramas'].includes(section.id),
  )
  const ActiveSection = active?.Component

  return (
    <div className="page-container">
      <Link to="/lojas" className="panel-link detail-back">
        <ArrowLeft size={15} /> Lojas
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
              <div className="record-meta">
                <span>
                  {record.code} · {record.city}, {record.state}
                </span>
                <StoreStatus active={record.active} />
              </div>
            </div>
            {canEdit && (
              <Button
                onClick={() => {
                  setEditing(!editing)
                  setMessage('')
                }}
              >
                <Pencil size={15} /> {editing ? 'Fechar edição' : 'Editar loja'}
              </Button>
            )}
          </div>
          {message && (
            <p className="success save-message" role="status">
              {message}
            </p>
          )}
          {editing && canEdit && (
            <StoreForm
              record={record}
              close={() => setEditing(false)}
              saved={() => {
                setEditing(false)
                setMessage('Loja salva com sucesso.')
              }}
            />
          )}
          <nav className="detail-tabs" aria-label="Seções da loja">
            {tabs.map((section) => (
              <Link
                key={section.id}
                className="detail-tab"
                aria-current={section.id === active?.id ? 'page' : undefined}
                to={section.id === 'geral' ? `/lojas/${id}` : `?aba=${section.id}`}
                preventScrollReset
              >
                {section.label}
              </Link>
            ))}
          </nav>
          {ActiveSection ? (
            <ActiveSection key={`${id}:${active.id}`} id={id} />
          ) : (
            <StoreOverview store={record} />
          )}
        </>
      )}
    </div>
  )
}

export function CompareStoresPage() {
  const [params] = useSearchParams()
  const requested = new Set(params.getAll('loja'))
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const stores = context.data?.stores.filter((store) => requested.has(store.id)) ?? []
  return (
    <div className="page-container">
      <Link to="/lojas" className="panel-link detail-back">
        <ArrowLeft size={15} /> Lojas
      </Link>
      <div className="page-heading">
        <div>
          <h1>Comparar lojas</h1>
          <p>Compare as características comerciais das unidades selecionadas.</p>
        </div>
      </div>
      <section className="panel" aria-label="Comparação de lojas">
        {context.isError ? (
          <ErrorState error={context.error} retry={() => void context.refetch()} />
        ) : !context.data ? (
          <Busy />
        ) : stores.length < 2 ? (
          <EmptyState>Selecione pelo menos duas lojas no cadastro.</EmptyState>
        ) : (
          <StoreComparison stores={stores} />
        )}
      </section>
    </div>
  )
}
