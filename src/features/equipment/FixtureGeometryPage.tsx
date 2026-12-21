import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Copy, Plus, Trash2 } from 'lucide-react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Busy, Button, ErrorState, Select } from '../../components/ui/controls'
import type { FixtureGeometry, FixtureModule } from '../../contracts/fixture-geometry'
import {
  geometryError,
  maxModules,
  maxShelves,
  moduleGap,
  newShelf,
  shelfCount,
} from '../../engine/fixture-geometry'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { ApiError } from '../../services/api/client'
import { operationsApi } from '../../services/api/operations'
import { useWorkspace } from '../../stores/workspace'
import { FixtureDrawing } from './FixtureGeometryPanel'
import { useFixtureGeometry } from './use-fixture-geometry'

import { ModuleForm, ShelfForm } from './GeometryFields'

function GeometryEditor({
  id,
  initial,
  reload,
}: {
  id: string
  initial: FixtureGeometry
  reload: () => Promise<FixtureGeometry | undefined>
}) {
  const [base, setBase] = useState(initial)
  const [modules, setModules] = useState(initial.modules)
  const [moduleId, setModuleId] = useState<string | undefined>(initial.modules[0]?.id)
  const [shelfId, setShelfId] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const mutation = useMutation({
    mutationFn: () =>
      operationsApi.saveFixtureGeometry(scope, id, { revision: base.revision, modules }),
    onSuccess: (record) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      queryClient.setQueryData(['company', scope.companyId, 'fixture-geometry', id, []], record)
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
      navigate(`/equipamentos/${id}`, { state: { saved: 'Geometria salva com sucesso.' } })
    },
  })
  const module = modules.find((item) => item.id === moduleId) ?? modules[0]
  const shelf = module?.shelves.find((item) => item.id === shelfId) ?? module?.shelves[0]
  const invalid = geometryError(base.dimensions, modules)
  const gap = invalid ? { start: 0, size: 0 } : moduleGap(base.dimensions, modules)
  const count = shelfCount(modules)
  const candidate = module && !invalid && count < maxShelves ? newShelf(module, 'new') : null
  const canAdd = !invalid && modules.length < maxModules && gap.size > 0
  const canDuplicate =
    canAdd && module && gap.size >= module.width && count + module.shelves.length <= maxShelves
  const stale =
    mutation.error instanceof ApiError && mutation.error.code === 'STALE_FIXTURE_GEOMETRY'

  function updateModule(patch: Partial<FixtureModule>) {
    setModules(modules.map((item) => (item.id === module.id ? { ...item, ...patch } : item)))
  }

  function insertModule(duplicate: boolean) {
    if (!canAdd || (duplicate && !canDuplicate)) return
    const record: FixtureModule = duplicate
      ? { ...module, shelves: module.shelves.map((item) => ({ ...item, id: crypto.randomUUID() })) }
      : {
          width: gap.size,
          height: module.height,
          depth: module.depth,
          shelves: [],
          id: '',
          name: '',
          x: 0,
        }
    record.id = crypto.randomUUID()
    record.name = `Módulo ${modules.length + 1}`
    record.x = gap.start
    setModules([...modules, record])
    setModuleId(record.id)
    setShelfId('')
  }

  async function loadLatest() {
    setRefreshing(true)
    try {
      const latest = await reload()
      if (latest) {
        setBase(latest)
        setModules(latest.modules)
        setModuleId(latest.modules[0]?.id)
        setShelfId('')
        mutation.reset()
      }
    } finally {
      setRefreshing(false)
    }
  }

  return (
    <form
      className="fixture-geometry-form store-form"
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        if (!invalid && !mutation.isPending && !stale && !refreshing) mutation.mutate()
      }}
    >
      {mutation.error && (
        <p className="alert" role="alert">
          {mutation.error.message}
        </p>
      )}
      {stale && (
        <div>
          <Button onClick={() => void loadLatest()} disabled={refreshing}>
            Descartar alterações e carregar versão atual
          </Button>
        </div>
      )}
      <div className="fixture-editor">
        <section className="panel detail-panel">
          <div className="panel-heading">
            <h2>Prévia da geometria</h2>
          </div>
          {invalid ? (
            <p className="alert" role="alert">
              {invalid}
            </p>
          ) : (
            <FixtureDrawing
              dimensions={base.dimensions}
              modules={modules}
              moduleId={module?.id}
              shelfId={shelf?.id}
            />
          )}
          <p className="form-hint">
            {modules.length} de {maxModules} módulos · {count} de {maxShelves} prateleiras
          </p>
        </section>
        {module && (
          <div className="fixture-editor__fields">
            <fieldset
              className="panel detail-panel fixture-fieldset"
              disabled={mutation.isPending || refreshing}
            >
              <legend>Módulos</legend>
              <label>
                Módulo em edição
                <Select
                  value={module.id}
                  onChange={(event) => {
                    setModuleId(event.target.value)
                    setShelfId('')
                  }}
                >
                  {modules.map((item, index) => (
                    <option key={item.id} value={item.id}>
                      {index + 1}. {item.name}
                    </option>
                  ))}
                </Select>
              </label>
              <div className="fixture-actions">
                <Button disabled={!canAdd} onClick={() => insertModule(false)}>
                  <Plus size={15} /> Adicionar módulo
                </Button>
                <Button disabled={!canDuplicate} onClick={() => insertModule(true)}>
                  <Copy size={15} /> Duplicar módulo
                </Button>
                <Button
                  disabled={modules.length <= 1}
                  onClick={() => {
                    setModules(modules.filter((item) => item.id !== module.id))
                    setModuleId(undefined)
                    setShelfId('')
                  }}
                >
                  <Trash2 size={15} /> Remover módulo
                </Button>
              </div>
              {!invalid && gap.size === 0 && modules.length < maxModules && (
                <p className="form-hint">
                  Reduza a largura de um módulo ou amplie o equipamento para liberar espaço.
                </p>
              )}
              {!invalid &&
                canAdd &&
                !canDuplicate &&
                count + module.shelves.length <= maxShelves && (
                  <p className="form-hint">
                    A duplicação precisa de uma faixa livre com a largura do módulo selecionado.
                  </p>
                )}
              <ModuleForm module={module} change={updateModule} />
            </fieldset>
            <fieldset
              className="panel detail-panel fixture-fieldset"
              disabled={mutation.isPending || refreshing}
            >
              <legend>Prateleiras</legend>
              {shelf ? (
                <label>
                  Prateleira em edição
                  <Select value={shelf.id} onChange={(event) => setShelfId(event.target.value)}>
                    {module.shelves.map((item, index) => (
                      <option key={item.id} value={item.id}>
                        {index + 1}. {item.name}
                      </option>
                    ))}
                  </Select>
                </label>
              ) : (
                <p className="form-hint">Este módulo está sem prateleiras.</p>
              )}
              <div className="fixture-actions">
                <Button
                  disabled={!candidate}
                  onClick={() => {
                    if (!candidate) return
                    const record = { ...candidate, id: crypto.randomUUID() }
                    updateModule({ shelves: [...module.shelves, record] })
                    setShelfId(record.id)
                  }}
                >
                  <Plus size={15} /> Adicionar prateleira
                </Button>
                {shelf && (
                  <Button
                    onClick={() => {
                      updateModule({
                        shelves: module.shelves.filter((item) => item.id !== shelf.id),
                      })
                      setShelfId('')
                    }}
                  >
                    <Trash2 size={15} /> Remover prateleira
                  </Button>
                )}
              </div>
              {shelf && (
                <ShelfForm
                  shelf={shelf}
                  change={(patch) =>
                    updateModule({
                      shelves: module.shelves.map((item) =>
                        item.id === shelf.id ? { ...item, ...patch } : item,
                      ),
                    })
                  }
                />
              )}
            </fieldset>
          </div>
        )}
      </div>
      <div className="form-actions">
        <Link className="button button--secondary" to={`/equipamentos/${id}`}>
          Cancelar
        </Link>
        <Button
          type="submit"
          variant="primary"
          disabled={Boolean(invalid) || mutation.isPending || stale || refreshing}
        >
          {mutation.isPending ? 'Salvando…' : 'Salvar geometria'}
        </Button>
      </div>
    </form>
  )
}

export function FixtureGeometryPage() {
  const { id = '' } = useParams()
  const fixture = useCompanyQuery(
    ['fixture', id],
    (scope, signal) => operationsApi.fixture(scope, id, signal),
    false,
  )
  const geometry = useFixtureGeometry(id)
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to={`/equipamentos/${id}`}>
        <ArrowLeft size={15} /> Equipamento
      </Link>
      <div className="page-heading">
        <div>
          <h1>Configurar geometria</h1>
          {fixture.data && (
            <p>
              {fixture.data.code} · {fixture.data.name}
            </p>
          )}
        </div>
      </div>
      {geometry.isError && (
        <ErrorState error={geometry.error} retry={() => void geometry.refetch()} />
      )}
      {geometry.data ? (
        <GeometryEditor
          key={id}
          id={id}
          initial={geometry.data}
          reload={async () => {
            const result = await geometry.refetch()
            return result.isSuccess ? result.data : undefined
          }}
        />
      ) : (
        !geometry.isError && <Busy />
      )}
    </div>
  )
}
