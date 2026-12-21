import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft } from 'lucide-react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Busy, Button, ErrorState, Select } from '../../components/ui/controls'
import { projectPriorities, projectStatuses } from '../../contracts/planning'
import type { Project, ProjectFields } from '../../contracts/planning'
import { projectFieldsSchema } from '../../contracts/planning-validation'
import type { Workspace } from '../../contracts/workspace'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { ApiError } from '../../services/api/client'
import { planningApi } from '../../services/api/planning'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'
import { useProject } from './use-project'

const emptyProject: ProjectFields = {
  name: '',
  description: '',
  objective: '',
  category: '',
  storeIds: [],
  clusterIds: [],
  owners: [],
  priority: 'normal',
  status: 'planned',
  startDate: '',
  dueDate: '',
}

function toggled<T>(current: T[], value: T) {
  return current.includes(value) ? current.filter((item) => item !== value) : [...current, value]
}

function ProjectForm({
  workspace,
  source,
  duplicate,
}: {
  workspace: Workspace
  source?: Project
  duplicate?: boolean
}) {
  const navigate = useNavigate()
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const selectedStores = useWorkspace((state) => state.storeIds)
  const canViewClusters = useMembership()?.permissions.includes('CLUSTER_VIEW')
  const [error, setError] = useState('')
  const [fields, setFields] = useState<ProjectFields>(() => {
    if (source && duplicate)
      return {
        ...source,
        name: `Cópia de ${source.name}`.slice(0, 120),
        status: 'planned',
        storeIds: source.storeIds.filter((id) =>
          workspace.stores.some((store) => store.id === id && store.active),
        ),
      }
    return (
      source ?? {
        ...emptyProject,
        storeIds: workspace.stores
          .filter((store) => store.active && selectedStores.includes(store.id))
          .map((store) => store.id),
      }
    )
  })
  const categories = workspace.activeCategories ?? workspace.categories
  const back = source ? `/projetos/${source.id}` : '/projetos'
  const mutation = useMutation({
    mutationFn: (values: ProjectFields) =>
      source && !duplicate
        ? planningApi.updateProject(scope, source.id, { ...values, revision: source.revision })
        : planningApi.createProject(scope, values),
    onSuccess: (record) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
      const inScope =
        !current.storeIds.length || current.storeIds.some((id) => record.storeIds.includes(id))
      navigate(inScope ? `/projetos/${record.id}` : '/projetos', {
        replace: true,
        state: { saved: true, outsideStoreFilter: !inScope },
      })
    },
  })
  const stale = mutation.error instanceof ApiError && mutation.error.code === 'STALE_PROJECT'

  function change<K extends keyof ProjectFields>(key: K, value: ProjectFields[K]) {
    setFields((previous) => ({ ...previous, [key]: value }))
  }

  return (
    <section className="panel detail-panel" aria-label="Cadastro do projeto">
      <form
        className="store-form"
        onSubmit={(event) => {
          event.preventDefault()
          if (mutation.isPending || stale) return
          const parsed = projectFieldsSchema.safeParse(fields)
          if (!parsed.success) {
            setError('Informe o nome, a categoria, ao menos um responsável e uma loja.')
            return
          }
          if (fields.startDate && fields.dueDate && fields.dueDate < fields.startDate) {
            setError('O prazo deve ser igual ou posterior à data de início.')
            return
          }
          setError('')
          mutation.mutate(parsed.data)
        }}
      >
        {(error || mutation.error) && (
          <p className="alert" role="alert">
            {error || mutation.error?.message}
          </p>
        )}
        <fieldset className="planning-fieldset" disabled={mutation.isPending}>
          <legend>Dados do projeto</legend>
          <div className="store-form__grid">
            <label>
              Nome do projeto
              <input
                className="field-input"
                required
                maxLength={120}
                value={fields.name}
                onChange={(e) => change('name', e.target.value)}
              />
            </label>
            <label>
              Categoria
              <Select
                required
                value={fields.category}
                onChange={(e) => change('category', e.target.value)}
              >
                <option value="">Selecione a categoria</option>
                {fields.category && !categories.includes(fields.category) && (
                  <option>{fields.category}</option>
                )}
                {categories.map((category) => (
                  <option key={category}>{category}</option>
                ))}
              </Select>
            </label>
            <label>
              Prioridade
              <Select
                value={fields.priority}
                onChange={(e) => change('priority', e.target.value as ProjectFields['priority'])}
              >
                {Object.entries(projectPriorities).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </Select>
            </label>
            <label>
              Status do projeto
              <Select
                value={fields.status}
                onChange={(e) => change('status', e.target.value as ProjectFields['status'])}
              >
                {Object.entries(projectStatuses).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </Select>
            </label>
            <label>
              Data de início
              <input
                type="date"
                className="field-input"
                value={fields.startDate}
                onChange={(e) => change('startDate', e.target.value)}
              />
            </label>
            <label>
              Prazo
              <input
                type="date"
                className="field-input"
                value={fields.dueDate}
                onChange={(e) => change('dueDate', e.target.value)}
              />
            </label>
          </div>
          <label>
            Descrição
            <textarea
              className="field-input"
              rows={3}
              maxLength={1000}
              value={fields.description}
              onChange={(e) => change('description', e.target.value)}
            />
          </label>
          <label>
            Objetivo
            <textarea
              className="field-input"
              rows={2}
              maxLength={500}
              value={fields.objective}
              onChange={(e) => change('objective', e.target.value)}
            />
          </label>
        </fieldset>
        <fieldset className="planning-fieldset" disabled={mutation.isPending}>
          <legend>Responsáveis</legend>
          <div className="planning-choices">
            {workspace.owners.map((owner) => (
              <label className="check-label" key={owner}>
                <input
                  type="checkbox"
                  checked={fields.owners.includes(owner)}
                  onChange={() => change('owners', toggled(fields.owners, owner))}
                />{' '}
                {owner}
              </label>
            ))}
          </div>
        </fieldset>
        {canViewClusters && workspace.clusters.length > 0 && (
          <fieldset className="planning-fieldset" disabled={mutation.isPending}>
            <legend>Clusters</legend>
            <div className="planning-choices">
              {workspace.clusters.map((cluster) => (
                <label className="check-label" key={cluster.id}>
                  <input
                    type="checkbox"
                    checked={fields.clusterIds.includes(cluster.id)}
                    onChange={() => change('clusterIds', toggled(fields.clusterIds, cluster.id))}
                  />{' '}
                  {cluster.name}
                </label>
              ))}
            </div>
            <div>
              <Button
                disabled={!fields.clusterIds.length}
                onClick={() =>
                  change('storeIds', [
                    ...new Set([
                      ...fields.storeIds,
                      ...workspace.stores
                        .filter(
                          (store) =>
                            store.active &&
                            store.clusterIds.some((id) => fields.clusterIds.includes(id)),
                        )
                        .map((store) => store.id),
                    ]),
                  ])
                }
              >
                Incluir lojas dos clusters
              </Button>
            </div>
          </fieldset>
        )}
        <fieldset className="planning-fieldset" disabled={mutation.isPending}>
          <legend>Lojas do projeto</legend>
          <div className="planning-choices">
            {workspace.stores
              .filter((store) => store.active || fields.storeIds.includes(store.id))
              .map((store) => (
                <label className="check-label" key={store.id}>
                  <input
                    type="checkbox"
                    checked={fields.storeIds.includes(store.id)}
                    onChange={() => change('storeIds', toggled(fields.storeIds, store.id))}
                  />{' '}
                  {store.name}
                  {!store.active && ' (inativa)'}
                </label>
              ))}
          </div>
        </fieldset>
        <div className="form-actions">
          <Link className="button button--secondary" to={back}>
            Cancelar
          </Link>
          <Button type="submit" variant="primary" disabled={mutation.isPending || stale}>
            {mutation.isPending ? 'Salvando…' : 'Salvar projeto'}
          </Button>
        </div>
      </form>
    </section>
  )
}

export function NewProjectPage() {
  const workspace = useCompanyQuery(['context'], workspaceApi.context, false)
  return (
    <div className="page-container">
      <Link to="/projetos" className="panel-link detail-back">
        <ArrowLeft size={15} /> Projetos
      </Link>
      <div className="page-heading">
        <h1>Novo projeto</h1>
      </div>
      {workspace.isError ? (
        <ErrorState error={workspace.error} retry={() => void workspace.refetch()} />
      ) : workspace.data ? (
        <ProjectForm workspace={workspace.data} />
      ) : (
        <Busy />
      )}
    </div>
  )
}

export function EditProjectPage({ duplicate = false }: { duplicate?: boolean }) {
  const { id = '' } = useParams()
  const project = useProject(id)
  const workspace = useCompanyQuery(['context'], workspaceApi.context, false)
  const failed = project.isError ? project : workspace.isError ? workspace : null
  return (
    <div className="page-container">
      <Link to={`/projetos/${id}`} className="panel-link detail-back">
        <ArrowLeft size={15} /> Projeto
      </Link>
      <div className="page-heading">
        <h1>{duplicate ? 'Duplicar projeto' : 'Editar projeto'}</h1>
      </div>
      {failed ? (
        <ErrorState error={failed.error} retry={() => void failed.refetch()} />
      ) : workspace.data && project.data ? (
        <ProjectForm workspace={workspace.data} source={project.data} duplicate={duplicate} />
      ) : (
        <Busy />
      )}
    </div>
  )
}
