import { Link } from 'react-router-dom'
import { formatDate } from '../../app/config/locale'
import { ListToolbar, Pagination } from '../../components/tables/list-tools'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, EmptyState, ErrorState } from '../../components/ui/controls'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership } from '../../stores/workspace'

const status = { active: 'Em execução', scheduled: 'Agendada', closed: 'Concluída' } as const

export default function PublicationsPage() {
  const controls = useListControls()
  const canViewPlans = useMembership()?.permissions.includes('PLANOGRAM_VIEW')
  const query = useCompanyQuery(['publications', controls.filters], (scope, signal) =>
    workspaceApi.publications(scope, controls.filters, signal),
  )
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Publicações</h1>
          <p>Acompanhe a distribuição e a execução dos planogramas nas lojas.</p>
        </div>
      </div>
      <section className="panel list-panel" aria-label="Lista de publicações">
        <ListToolbar controls={controls} options={status} />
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
                      <th>Versão</th>
                      <th>Lojas</th>
                      <th>Responsável</th>
                      <th>Publicação</th>
                      <th>Prazo</th>
                      <th>Status</th>
                      <th>Execução</th>
                    </tr>
                  </thead>
                  <tbody>
                    {query.data.items.map((row) => (
                      <tr key={row.id}>
                        <td>
                          {canViewPlans ? (
                            <Link to={`/planogramas/${row.planogramId}`} className="record-link">
                              {row.planogram}
                            </Link>
                          ) : (
                            row.planogram
                          )}
                        </td>
                        <td>v{row.version}</td>
                        <td>{row.storeIds.length}</td>
                        <td>{row.owner}</td>
                        <td>{formatDate(row.publishedAt)}</td>
                        <td>{formatDate(row.dueAt)}</td>
                        <td>
                          <Badge
                            tone={
                              row.status === 'closed'
                                ? 'green'
                                : row.status === 'active'
                                  ? 'blue'
                                  : 'amber'
                            }
                          >
                            {status[row.status]}
                          </Badge>
                        </td>
                        <td>
                          <div className="progress-cell">
                            <progress
                              aria-label={`Execução de ${row.planogram}`}
                              max={100}
                              value={row.executionRate}
                            />
                            <span>{row.executionRate}%</span>
                          </div>
                        </td>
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
