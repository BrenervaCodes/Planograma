import { useState } from 'react'
import { ArrowLeft, Copy, Pencil, Plus } from 'lucide-react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { formatDateTime } from '../../app/config/locale'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, ErrorState } from '../../components/ui/controls'
import { draftViewPermissions, projectPriorities, projectStatuses } from '../../contracts/planning'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { planningApi } from '../../services/api/planning'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership } from '../../stores/workspace'
import { PlanogramBadge } from '../dashboard/status'
import { useProject } from './use-project'

const dateText = (date: string) => (date ? date.split('-').reverse().join('/') : '—')

export function ProjectsPage() {
  const controls = useListControls()
  const { state } = useLocation()
  const permissions = useMembership()?.permissions ?? []
  const query = useCompanyQuery(['projects', controls.filters], (scope, signal) =>
    planningApi.projects(scope, controls.filters, signal),
  )
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Projetos</h1>
          <p>Organize lojas, responsáveis e planogramas por projeto.</p>
        </div>
        {permissions.includes('PROJECT_MANAGE') && (
          <Link to="/projetos/novo" className="button button--primary">
            <Plus size={16} /> Novo projeto
          </Link>
        )}
      </div>
      {state?.outsideStoreFilter && (
        <p className="success save-message" role="status">
          Projeto salvo. Ajuste a seleção de lojas para encontrá-lo na lista.
        </p>
      )}
      <PagedTable
        label="Lista de projetos"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        columns={[
          {
            title: 'Projeto',
            cell: (row) => (
              <Link className="record-link" to={`/projetos/${row.id}`}>
                {row.name}
              </Link>
            ),
          },
          { title: 'Categoria', cell: (row) => row.category },
          { title: 'Responsáveis', cell: (row) => row.owners.join(', ') },
          { title: 'Lojas', cell: (row) => row.storeIds.length },
          { title: 'Prioridade', cell: (row) => projectPriorities[row.priority] },
          { title: 'Prazo', cell: (row) => dateText(row.dueDate) },
          {
            title: 'Status',
            cell: (row) => (
              <Badge tone={row.status === 'in_progress' ? 'blue' : 'neutral'}>
                {projectStatuses[row.status]}
              </Badge>
            ),
          },
        ]}
      >
        <ListToolbar controls={controls} options={projectStatuses} />
      </PagedTable>
    </div>
  )
}

function ProjectPlanograms({ id, editorAccess }: { id: string; editorAccess: boolean }) {
  const [page, setPage] = useState(1)
  const filters = { projectId: id, page, pageSize: 10 }
  const query = useCompanyQuery(['planograms', filters], (scope, signal) =>
    workspaceApi.planograms(scope, filters, signal),
  )
  return (
    <PagedTable
      label="Planogramas do projeto"
      query={query}
      rowKey={(row) => row.id}
      onPageChange={setPage}
      empty="Nenhum planograma associado ao projeto nas lojas selecionadas."
      columns={[
        {
          title: 'Planograma',
          cell: (row) => (
            <Link className="record-link" to={`/planogramas/${row.id}`}>
              {row.name}
            </Link>
          ),
        },
        { title: 'Responsável', cell: (row) => row.owner },
        { title: 'Status', cell: (row) => <PlanogramBadge status={row.status} /> },
        { title: 'Atualização', cell: (row) => formatDateTime(row.updatedAt) },
        {
          title: 'Ações',
          cell: (row) =>
            editorAccess && row.status === 'draft' ? (
              <Link to={`/planogramas/${row.id}/editor`} className="panel-link">
                Abrir editor
              </Link>
            ) : (
              <Link to={`/planogramas/${row.id}`} className="panel-link">
                Consultar
              </Link>
            ),
        },
      ]}
    >
      <div className="panel-heading">
        <h2>Planogramas do projeto</h2>
      </div>
    </PagedTable>
  )
}

export function ProjectPage() {
  const { id = '' } = useParams()
  const { state } = useLocation()
  const permissions = useMembership()?.permissions ?? []
  const query = useProject(id)
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const project = query.data
  const editorAccess = draftViewPermissions.every((permission) => permissions.includes(permission))
  return (
    <div className="page-container">
      <Link to="/projetos" className="panel-link detail-back">
        <ArrowLeft size={15} /> Projetos
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !project ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{project.name}</h1>
              <Badge>{projectStatuses[project.status]}</Badge>
            </div>
            <div className="planning-actions">
              {permissions.includes('PROJECT_MANAGE') && (
                <>
                  <Link to={`/projetos/${id}/editar`} className="button button--secondary">
                    <Pencil size={15} /> Editar projeto
                  </Link>
                  <Link to={`/projetos/${id}/duplicar`} className="button button--secondary">
                    <Copy size={15} /> Duplicar projeto
                  </Link>
                </>
              )}
              {editorAccess &&
                permissions.includes('PLANOGRAM_CREATE') &&
                project.status !== 'archived' && (
                  <Link to={`/projetos/${id}/planogramas/novo`} className="button button--primary">
                    <Plus size={16} /> Novo planograma
                  </Link>
                )}
            </div>
          </div>
          {state?.saved && (
            <p className="success save-message" role="status">
              Projeto salvo com sucesso.
            </p>
          )}
          <section className="panel detail-panel">
            <div className="panel-heading">
              <h2>Dados do projeto</h2>
            </div>
            <dl className="detail-grid">
              {[
                ['Categoria', project.category],
                ['Prioridade', projectPriorities[project.priority]],
                ['Responsáveis', project.owners.join(', ')],
                ['Início', dateText(project.startDate)],
                ['Prazo', dateText(project.dueDate)],
                ['Atualização', formatDateTime(project.updatedAt)],
                ['Descrição', project.description || '—'],
                ['Objetivo', project.objective || '—'],
              ].map(([label, value]) => (
                <div key={label}>
                  <dt>{label}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
            {context.isError ? (
              <ErrorState error={context.error} retry={() => void context.refetch()} />
            ) : !context.data ? (
              <Busy />
            ) : (
              <dl className="detail-grid">
                <div>
                  <dt>Lojas vinculadas</dt>
                  <dd>
                    {context.data.stores
                      .filter((item) => project.storeIds.includes(item.id))
                      .map((item) => item.name)
                      .join(', ') || '—'}
                  </dd>
                </div>
                {permissions.includes('CLUSTER_VIEW') && (
                  <div>
                    <dt>Clusters</dt>
                    <dd>
                      {context.data.clusters
                        .filter((item) => project.clusterIds.includes(item.id))
                        .map((item) => item.name)
                        .join(', ') || '—'}
                    </dd>
                  </div>
                )}
              </dl>
            )}
          </section>
          {permissions.includes('PLANOGRAM_VIEW') && (
            <ProjectPlanograms id={id} editorAccess={editorAccess} />
          )}
        </>
      )}
    </div>
  )
}
