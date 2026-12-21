import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft } from 'lucide-react'
import { Link, Navigate, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { formatDate } from '../../app/config/locale'
import { queryClient } from '../../app/providers/session'
import { Pagination } from '../../components/tables/list-tools'
import { Busy, Button, EmptyState, ErrorState, Select } from '../../components/ui/controls'
import type { DraftCreate, DraftOrigin, Project } from '../../contracts/planning'
import type { Store } from '../../contracts/workspace'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { ApiError } from '../../services/api/client'
import { planningApi } from '../../services/api/planning'
import { workspaceApi } from '../../services/api/workspace'
import { useWorkspace } from '../../stores/workspace'
import { useProject } from './use-project'

function DraftForm({
  project,
  destination,
  categories,
  referenceStores,
  back,
}: {
  project?: Project
  destination: Store
  categories: string[]
  referenceStores: Store[]
  back: string
}) {
  const scope = useCompanyScope()
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [category, setCategory] = useState(project?.category ?? '')
  const [referenceStoreId, setReferenceStore] = useState('')
  const [referenceId, setReference] = useState('')
  const [page, setPage] = useState(1)
  const sourceStore = referenceStores.find((store) => store.id === referenceStoreId)
  const references = useCompanyQuery(
    ['planogram-references', referenceStoreId, category, page],
    (context, signal) =>
      sourceStore && category
        ? planningApi.references(context, sourceStore.id, category, { page, pageSize: 10 }, signal)
        : Promise.resolve(null),
  )
  const reference =
    references.data?.items.find((item) => item.id === referenceId) ?? references.data?.items[0]
  const mutation = useMutation({
    mutationFn: (fields: DraftCreate) => planningApi.createDraft(scope, fields),
    onError: (cause) => {
      if (cause instanceof ApiError && cause.code === 'STALE_REFERENCE') void references.refetch()
    },
    onSuccess: (created) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
      queryClient.setQueryData(
        ['company', scope.companyId, 'draft', created.planogram.id, scope.storeIds ?? []],
        created,
      )
      navigate(`/planogramas/${created.planogram.id}/editor`, { replace: true })
    },
  })

  function resetReference() {
    setReference('')
    setPage(1)
  }

  const origin: DraftOrigin | null = !referenceStoreId
    ? { kind: 'blank' }
    : sourceStore && reference && !references.isError && !references.isFetching
      ? {
          kind: 'copy',
          storeId: sourceStore.id,
          planogramId: reference.id,
          revision: reference.revision,
        }
      : null
  const ready = Boolean(
    name.trim() && categories.includes(category) && origin && !mutation.isPending,
  )

  return (
    <section className="panel detail-panel" aria-label="Cadastro do planograma">
      <form
        className="store-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (!ready || !origin) return
          mutation.mutate({
            name,
            category,
            origin,
            projectId: project?.id,
            storeId: destination.id,
          })
        }}
      >
        {mutation.error && <ErrorState error={mutation.error} />}
        <fieldset className="planning-fieldset" disabled={mutation.isPending}>
          <legend>Dados do rascunho</legend>
          <div className="store-form__grid">
            <label>
              Nome do planograma
              <input
                className="field-input"
                required
                maxLength={120}
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            </label>
            <label>
              Categoria do planograma
              <Select
                required
                value={categories.includes(category) ? category : ''}
                onChange={(event) => {
                  setCategory(event.target.value)
                  resetReference()
                }}
              >
                <option value="">Selecione a categoria</option>
                {categories.map((value) => (
                  <option key={value}>{value}</option>
                ))}
              </Select>
            </label>
            <label>
              Loja de referência
              <Select
                value={referenceStoreId}
                onChange={(event) => {
                  setReferenceStore(event.target.value)
                  resetReference()
                }}
              >
                <option value="">Novo modelo</option>
                {referenceStores.map((item) => (
                  <option value={item.id} key={item.id}>
                    {item.name}
                  </option>
                ))}
              </Select>
            </label>
          </div>
          {!categories.length && (
            <p className="form-hint">
              Cadastre as categorias no catálogo por meio da importação de produtos.
            </p>
          )}
          {!referenceStoreId && (
            <p className="form-hint">
              O editor abre com uma gôndola de 1,30 m e cinco prateleiras prontas para receber
              produtos.
            </p>
          )}
          {sourceStore && !category && (
            <p className="form-hint">
              Escolha uma categoria para consultar os planogramas da loja de referência.
            </p>
          )}
          {sourceStore &&
            category &&
            (references.isError ? (
              <ErrorState error={references.error} retry={() => void references.refetch()} />
            ) : references.isPending ? (
              <Busy label="Carregando planogramas de referência…" />
            ) : reference ? (
              <>
                <label>
                  Planograma de referência
                  <Select
                    value={reference.id}
                    onChange={(event) => setReference(event.target.value)}
                  >
                    {references.data?.items.map((item) => (
                      <option key={item.id} value={item.id}>
                        {item.name} · {item.code} · {formatDate(item.updatedAt)}
                      </option>
                    ))}
                  </Select>
                </label>
                {references.data && references.data.total > references.data.pageSize && (
                  <Pagination
                    result={references.data}
                    change={(next) => {
                      setPage(next)
                      setReference('')
                    }}
                  />
                )}
              </>
            ) : (
              <p className="form-hint">
                Esta loja ainda não tem um planograma com prateleiras nesta categoria. Escolha outra
                loja ou Novo modelo.
              </p>
            ))}
        </fieldset>
        <div className="form-actions">
          <Link className="button button--secondary" to={back}>
            Cancelar
          </Link>
          <Button variant="primary" type="submit" disabled={!ready}>
            {mutation.isPending ? 'Criando…' : 'Criar rascunho'}
          </Button>
        </div>
      </form>
    </section>
  )
}

function DraftCreation({ project }: { project?: Project }) {
  const [params] = useSearchParams()
  const workspace = useCompanyQuery(['context'], workspaceApi.context, false)
  const categories = useCompanyQuery(['planogram-categories'], planningApi.categories, false)
  const selected = useWorkspace((state) => state.storeIds)
  const stores =
    workspace.data?.stores.filter(
      (item) => item.active && (!selected.length || selected.includes(item.id)),
    ) ?? []
  const available = project ? stores.filter((item) => project.storeIds.includes(item.id)) : stores
  const [projectStoreId, setProjectStore] = useState('')
  const destinationId = project ? projectStoreId || available[0]?.id : params.get('loja')
  const destination = available.find((item) => item.id === destinationId)
  const back = project
    ? `/projetos/${project.id}`
    : destination
      ? `/planogramas?loja=${encodeURIComponent(destination.id)}`
      : '/planogramas'
  const failed = workspace.isError ? workspace : categories.isError ? categories : null

  if (!project && workspace.data && !destination) return <Navigate to="/planogramas" replace />
  return (
    <div className="page-container">
      <Link to={back} className="panel-link detail-back">
        <ArrowLeft size={15} /> {project ? 'Projeto' : 'Planogramas'}
      </Link>
      <div className="page-heading">
        <div>
          <h1>Novo planograma</h1>
          {destination && <p>Loja de destino · {destination.name}</p>}
        </div>
      </div>
      {failed ? (
        <ErrorState error={failed.error} retry={() => void failed.refetch()} />
      ) : !workspace.data || !categories.data ? (
        <Busy />
      ) : project?.status === 'archived' ? (
        <EmptyState>Reative o projeto para criar um planograma.</EmptyState>
      ) : !destination ? (
        <EmptyState>
          Nenhuma loja ativa disponível. <Link to="/lojas">Abrir lojas</Link>
        </EmptyState>
      ) : (
        <>
          {project && (
            <div className="panel detail-panel store-form">
              <label>
                Loja de destino
                <Select
                  value={destination.id}
                  onChange={(event) => setProjectStore(event.target.value)}
                >
                  {available.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name}
                    </option>
                  ))}
                </Select>
              </label>
            </div>
          )}
          <DraftForm
            key={destination.id}
            project={project}
            destination={destination}
            categories={categories.data}
            referenceStores={stores}
            back={back}
          />
        </>
      )}
    </div>
  )
}

export function ProjectDraftPage() {
  const { id = '' } = useParams()
  const query = useProject(id)
  if (query.isError || !query.data)
    return (
      <div className="page-container">
        <Link to={`/projetos/${id}`} className="panel-link detail-back">
          <ArrowLeft size={15} /> Projeto
        </Link>
        <div className="page-heading">
          <h1>Novo planograma</h1>
        </div>
        {query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : (
          <Busy />
        )}
      </div>
    )
  return <DraftCreation project={query.data} />
}

export default function NewDraftPage() {
  return <DraftCreation />
}
