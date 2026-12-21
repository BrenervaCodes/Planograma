import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { Link } from 'react-router-dom'
import { formatDimensions, number } from '../../app/config/locale'
import { queryClient } from '../../app/providers/session'
import { ListToolbar, Pagination } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import type { Column } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Button, Dialog, ErrorState, Select } from '../../components/ui/controls'
import { fixtureTypes } from '../../contracts/operations'
import type { StoreFixture, StoreFixtureFields } from '../../contracts/operations'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { ApiError } from '../../services/api/client'
import { operationsApi } from '../../services/api/operations'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'

function AllocationDialog({
  storeId,
  allocation,
  close,
  saved,
}: {
  storeId: string
  allocation?: StoreFixture
  close: () => void
  saved: () => void
}) {
  const scope = useCompanyScope()
  const session = useWorkspace((state) => state.session)
  const [selectedModel, setSelectedModel] = useState(
    allocation
      ? { id: allocation.id, label: `${allocation.code} · ${allocation.name}` }
      : undefined,
  )
  const [fields, setFields] = useState<StoreFixtureFields>({
    fixtureId: allocation?.id ?? '',
    aisle: allocation?.aisle ?? '',
    position: allocation?.position ?? '',
    category: allocation?.category ?? '',
    active: allocation?.assignmentActive ?? true,
  })
  const controls = useListControls()
  const filters = { ...controls.filters, status: 'active' }
  const models = useCompanyQuery(
    ['allocation-models', filters],
    (context, signal) => operationsApi.fixtures(context, filters, signal),
    false,
  )
  const workspace = useCompanyQuery(['context'], workspaceApi.context, false)
  const categories = workspace.data?.activeCategories ?? workspace.data?.categories ?? []
  const canSave = Boolean(fields.fixtureId && fields.aisle.trim() && fields.position.trim())
  const mutation = useMutation({
    mutationFn: () =>
      allocation
        ? operationsApi.updateStoreFixture(scope, storeId, allocation.assignmentId, {
            ...fields,
            revision: allocation.assignmentRevision,
          })
        : operationsApi.allocateFixture(scope, storeId, fields),
    onSuccess: async () => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      await queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
      if (useWorkspace.getState().session === session) saved()
    },
    onError: (cause) => {
      if (
        cause instanceof ApiError &&
        cause.code === 'STALE_FIXTURE_ASSIGNMENT' &&
        useWorkspace.getState().session === session
      ) {
        void queryClient.invalidateQueries({
          queryKey: ['company', scope.companyId, 'store', storeId, 'fixtures'],
        })
      }
    },
  })
  const stale =
    mutation.error instanceof ApiError && mutation.error.code === 'STALE_FIXTURE_ASSIGNMENT'

  return (
    <Dialog
      title={allocation ? 'Editar alocação' : 'Alocar equipamento'}
      close={() => {
        if (!mutation.isPending) close()
      }}
      className="fixture-allocation-dialog"
    >
      <form
        className="store-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (canSave && !stale && !mutation.isPending) mutation.mutate()
        }}
      >
        {mutation.error && (
          <p className="alert" role="alert">
            {mutation.error.message}
          </p>
        )}
        <fieldset className="fixture-fieldset" disabled={mutation.isPending}>
          <legend>Modelo do equipamento</legend>
          <label>
            Buscar modelo ativo
            <input
              type="search"
              className="field-input"
              value={controls.text}
              onChange={(event) => controls.setText(event.currentTarget.value)}
              placeholder="Nome ou código"
            />
          </label>
          {models.isError && (
            <ErrorState error={models.error} retry={() => void models.refetch()} />
          )}
          <label>
            Modelo
            <Select
              required
              value={fields.fixtureId}
              onChange={(event) => {
                const fixtureId = event.target.value
                const model = models.data?.items.find((item) => item.id === fixtureId)
                setFields({ ...fields, fixtureId })
                if (model)
                  setSelectedModel({ id: model.id, label: `${model.code} · ${model.name}` })
                else if (!fixtureId) setSelectedModel(undefined)
              }}
            >
              <option value="">
                {models.isPending ? 'Carregando modelos…' : 'Selecione um modelo'}
              </option>
              {selectedModel &&
                !models.data?.items.some((model) => model.id === selectedModel.id) && (
                  <option value={selectedModel.id}>{selectedModel.label}</option>
                )}
              {models.data?.items.map((model) => (
                <option key={model.id} value={model.id}>
                  {model.code} · {model.name}
                </option>
              ))}
            </Select>
          </label>
          {models.data &&
            (models.data.total > models.data.pageSize ? (
              <Pagination result={models.data} change={controls.setPage} />
            ) : (
              !models.data.total && (
                <p className="form-hint" role="status">
                  Nenhum modelo ativo encontrado.
                </p>
              )
            ))}
        </fieldset>
        <fieldset className="fixture-fieldset" disabled={mutation.isPending}>
          <legend>Localização na loja</legend>
          <div className="store-form__grid">
            <label>
              Corredor
              <input
                className="field-input"
                required
                maxLength={60}
                value={fields.aisle}
                onChange={(e) => setFields({ ...fields, aisle: e.target.value })}
              />
            </label>
            <label>
              Posição
              <input
                className="field-input"
                required
                maxLength={40}
                value={fields.position}
                onChange={(e) => setFields({ ...fields, position: e.target.value })}
              />
            </label>
            <label>
              Categoria
              <Select
                value={fields.category}
                onChange={(e) => setFields({ ...fields, category: e.target.value })}
              >
                <option value="">Sem categoria</option>
                {allocation?.category && !categories.includes(allocation.category) && (
                  <option>{allocation.category}</option>
                )}
                {categories.map((category) => (
                  <option key={category}>{category}</option>
                ))}
              </Select>
            </label>
          </div>
          {workspace.isError && (
            <ErrorState error={workspace.error} retry={() => void workspace.refetch()} />
          )}
          <label className="check-label">
            <input
              type="checkbox"
              checked={fields.active}
              onChange={(e) => setFields({ ...fields, active: e.target.checked })}
            />
            Alocação ativa
          </label>
        </fieldset>
        <div className="form-actions">
          <Button onClick={close} disabled={mutation.isPending}>
            Cancelar
          </Button>
          <Button
            variant="primary"
            type="submit"
            disabled={!canSave || mutation.isPending || stale}
          >
            {mutation.isPending ? 'Salvando…' : 'Salvar alocação'}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

export function StoreEquipment({ id }: { id: string }) {
  const canAllocate = useMembership()?.permissions.includes('STORE_MANAGE')
  const controls = useListControls()
  const [dialog, setDialog] = useState<StoreFixture | 'create' | null>(null)
  const [message, setMessage] = useState('')
  const query = useCompanyQuery(['store', id, 'fixtures', controls.filters], (scope, signal) =>
    operationsApi.storeFixtures(scope, id, controls.filters, signal),
  )
  const columns: Column<StoreFixture>[] = [
    {
      title: 'Equipamento',
      cell: (row) => (
        <Link className="record-link" to={`/equipamentos/${row.id}`}>
          {row.name}
        </Link>
      ),
    },
    { title: 'Tipo', cell: (row) => fixtureTypes[row.type] },
    { title: 'Corredor', cell: (row) => row.aisle },
    { title: 'Posição', cell: (row) => row.position },
    { title: 'Categoria', cell: (row) => row.category || '—' },
    { title: 'L × A × P', cell: (row) => formatDimensions(row.dimensions) },
    { title: 'Prateleiras', cell: (row) => number.format(row.shelfCount) },
    {
      title: 'Status',
      cell: (row) => (
        <Badge tone={row.active ? 'green' : 'neutral'}>
          {row.active ? 'Ativo' : row.assignmentActive ? 'Modelo inativo' : 'Inativo'}
        </Badge>
      ),
    },
  ]
  if (canAllocate)
    columns.push({
      title: 'Ações',
      cell: (row) => (
        <Button
          onClick={() => {
            setMessage('')
            setDialog(row)
          }}
          aria-label={`Editar alocação de ${row.name} em ${row.aisle}, ${row.position}`}
        >
          Editar alocação
        </Button>
      ),
    })

  return (
    <>
      {message && (
        <p className="success save-message" role="status">
          {message}
        </p>
      )}
      <PagedTable
        label="Equipamentos da loja"
        query={query}
        columns={columns}
        rowKey={(row) => row.assignmentId}
        onPageChange={controls.setPage}
        empty="Nenhum equipamento encontrado nesta loja."
      >
        <ListToolbar controls={controls} options={{ active: 'Ativo', inactive: 'Inativo' }}>
          {canAllocate && (
            <Button
              variant="primary"
              onClick={() => {
                setMessage('')
                setDialog('create')
              }}
            >
              <Plus size={15} /> Alocar equipamento
            </Button>
          )}
        </ListToolbar>
      </PagedTable>
      {dialog && canAllocate && (
        <AllocationDialog
          storeId={id}
          allocation={dialog === 'create' ? undefined : dialog}
          close={() => setDialog(null)}
          saved={() => {
            setDialog(null)
            setMessage('Alocação salva com sucesso.')
          }}
        />
      )}
    </>
  )
}
