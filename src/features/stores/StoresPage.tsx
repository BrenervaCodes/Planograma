import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Plus, SquarePen } from 'lucide-react'
import { number } from '../../app/config/locale'
import { ListToolbar, Pagination } from '../../components/tables/list-tools'
import { useListControls } from '../../components/tables/use-list-controls'
import {
  Busy,
  Button,
  EmptyState,
  ErrorState,
  IconButton,
  Select,
} from '../../components/ui/controls'
import type { Store } from '../../contracts/workspace'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'

import { StoreForm } from './StoreForm'
import { StoreStatus } from './StoreFacts'

const statuses = { active: 'Ativa', inactive: 'Inativa' }
export default function StoresPage() {
  const controls = useListControls()
  const permissions = useMembership()?.permissions ?? []
  const canEdit = permissions.includes('STORE_MANAGE')
  const [editing, setEditing] = useState<Store | 'new' | null>(null)
  const [message, setMessage] = useState('')
  const [filters, setFilters] = useState({ region: '', banner: '', clusterId: '' })
  const [selected, setSelected] = useState<string[]>([])
  const setContextStores = useWorkspace((state) => state.setStores)
  const contextStores = useWorkspace((state) => state.storeIds)
  const workspace = useCompanyQuery(['context'], workspaceApi.context, false)
  const params = { ...controls.filters, ...filters }
  const query = useCompanyQuery(['stores', params], (scope, signal) =>
    workspaceApi.stores(scope, params, signal),
  )
  const changeFilter = (key: keyof typeof filters, value: string) => {
    setFilters({ ...filters, [key]: value })
    controls.setPage(1)
  }
  const regions = [...new Set(workspace.data?.stores.map((store) => store.region))].sort()
  const banners = [...new Set(workspace.data?.stores.map((store) => store.banner))].sort()
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Lojas</h1>
          <p>Consulte as unidades e mantenha o cadastro operacional atualizado.</p>
        </div>
        <div className="planning-actions">
          {canEdit && (
            <Button
              variant="primary"
              onClick={() => {
                setMessage('')
                setEditing('new')
              }}
            >
              <Plus size={17} /> Nova loja
            </Button>
          )}
        </div>
      </div>
      {message && (
        <p className="success save-message" role="status">
          {message}
        </p>
      )}
      {editing && canEdit && (
        <StoreForm
          key={editing === 'new' ? 'new' : editing.id}
          record={editing === 'new' ? null : editing}
          close={() => setEditing(null)}
          saved={() => {
            setEditing(null)
            setMessage('Loja salva com sucesso.')
          }}
        />
      )}
      <section className="panel list-panel" aria-label="Lista de lojas">
        <ListToolbar controls={controls} options={statuses}>
          <Select
            aria-label="Filtrar lojas por regional"
            value={filters.region}
            onChange={(event) => changeFilter('region', event.target.value)}
          >
            <option value="">Todas as regionais</option>
            {regions.map((region) => (
              <option key={region}>{region}</option>
            ))}
          </Select>
          <Select
            aria-label="Filtrar lojas por bandeira"
            value={filters.banner}
            onChange={(event) => changeFilter('banner', event.target.value)}
          >
            <option value="">Todas as bandeiras</option>
            {banners.map((banner) => (
              <option key={banner}>{banner}</option>
            ))}
          </Select>
          <Select
            aria-label="Filtrar lojas por cluster"
            value={filters.clusterId}
            onChange={(event) => changeFilter('clusterId', event.target.value)}
          >
            <option value="">Todos os clusters</option>
            {workspace.data?.clusters.map((cluster) => (
              <option key={cluster.id} value={cluster.id}>
                {cluster.name}
              </option>
            ))}
          </Select>
        </ListToolbar>
        {(selected.length > 0 || contextStores.length > 0) && (
          <div className="selection-toolbar">
            {selected.length > 0 && (
              <>
                <span role="status">
                  {selected.length}{' '}
                  {selected.length === 1 ? 'loja selecionada' : 'lojas selecionadas'}
                </span>
                {selected.length > 1 && (
                  <Link
                    className="button button--secondary"
                    to={`/lojas/comparar?${new URLSearchParams(selected.map((id) => ['loja', id]))}`}
                  >
                    Comparar lojas
                  </Link>
                )}
                <Button
                  variant="ghost"
                  onClick={() => {
                    setContextStores(selected)
                    setSelected([])
                    controls.setPage(1)
                  }}
                >
                  Usar no workspace
                </Button>
                <Button variant="ghost" onClick={() => setSelected([])}>
                  Limpar seleção
                </Button>
              </>
            )}
            {contextStores.length > 0 && (
              <Button
                variant="ghost"
                onClick={() => {
                  setContextStores([])
                  controls.setPage(1)
                }}
              >
                Ver todas as lojas do workspace
              </Button>
            )}
          </div>
        )}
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
                      <th scope="col">
                        <span className="sr-only">Selecionar</span>
                      </th>
                      <th>Código ERP</th>
                      <th>Loja</th>
                      <th>Cidade</th>
                      <th>Regional</th>
                      <th>Formato</th>
                      <th>Área</th>
                      <th>Status</th>
                      {canEdit && (
                        <th>
                          <span className="sr-only">Editar</span>
                        </th>
                      )}
                    </tr>
                  </thead>
                  <tbody>
                    {query.data.items.map((record) => (
                      <tr key={record.id}>
                        <td>
                          <input
                            type="checkbox"
                            aria-label={`Selecionar ${record.name}`}
                            checked={selected.includes(record.id)}
                            onChange={(event) => {
                              const checked = event.target.checked
                              setSelected((previous) =>
                                checked
                                  ? [...previous, record.id]
                                  : previous.filter((id) => id !== record.id),
                              )
                            }}
                          />
                        </td>
                        <td>{record.code}</td>
                        <td>
                          <Link className="record-link" to={`/lojas/${record.id}`}>
                            {record.name}
                          </Link>
                        </td>
                        <td>
                          {record.city} – {record.state}
                        </td>
                        <td>{record.region}</td>
                        <td>{record.format}</td>
                        <td>{number.format(record.salesArea)} m²</td>
                        <td>
                          <StoreStatus active={record.active} />
                        </td>
                        {canEdit && (
                          <td>
                            <IconButton
                              label={`Editar ${record.name}`}
                              onClick={() => {
                                setMessage('')
                                setEditing(record)
                                window.scrollTo({ top: 0, behavior: 'instant' })
                              }}
                            >
                              <SquarePen size={15} />
                            </IconButton>
                          </td>
                        )}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <EmptyState />
            )}
            <Pagination result={query.data} change={controls.setPage} />
          </>
        )}
      </section>
    </div>
  )
}
