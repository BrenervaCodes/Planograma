import { useState } from 'react'
import { Link } from 'react-router-dom'
import {
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
  BadgeCheck,
  Check,
  ChevronRight,
  ClipboardList,
  Clock3,
  Database,
  FileBox,
  LayoutGrid,
  Send,
  Store,
} from 'lucide-react'
import { Badge, EmptyState, ErrorState } from '../../components/ui/controls'
import { decimal, formatDate, formatRelative, initials, number } from '../../app/config/locale'
import { isActivityTarget } from '../../app/router/activity-target'
import { workspaceApi } from '../../services/api/workspace'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { useMembership } from '../../stores/workspace'
import type {
  Activity,
  Dashboard,
  DashboardFilters as Filters,
  DashboardMetric,
} from '../../contracts/workspace'
import { DashboardFilters, PeriodSelect } from './DashboardFilters'
import { DistributionChart, ExecutionChart } from './DashboardCharts'
import { PlanogramBadge } from './status'

const metricCards = [
  { key: 'stores', title: 'Lojas ativas', icon: Store, tone: 'green' },
  { key: 'published', title: 'Planogramas publicados', icon: LayoutGrid, tone: 'blue' },
  { key: 'pending', title: 'Aguardando execução', icon: Clock3, tone: 'amber' },
  { key: 'compliance', title: 'Conformidade média', icon: BadgeCheck, tone: 'green' },
] as const

const activityIcons = {
  published: Send,
  approved: Check,
  imported: Database,
  executed: ClipboardList,
  review: FileBox,
}

function MetricValue({
  metric,
  percentage,
  inverse,
}: {
  metric: DashboardMetric
  percentage: boolean
  inverse: boolean
}) {
  const DeltaIcon = metric.delta !== null && metric.delta < 0 ? ArrowDownRight : ArrowUpRight
  const positive = metric.delta !== null && (inverse ? metric.delta <= 0 : metric.delta >= 0)
  return (
    <>
      <strong className="metric-value">
        {percentage ? `${decimal.format(metric.value)}%` : number.format(metric.value)}
      </strong>
      <div className="metric-caption">
        {metric.delta === null ? (
          <span>Contexto selecionado</span>
        ) : (
          <>
            <span className={`metric-change${positive ? ' metric-change--positive' : ''}`}>
              <DeltaIcon size={13} />
              {metric.delta > 0 ? '+' : ''}
              {decimal.format(metric.delta)}
              {percentage ? ' p.p.' : ''}
            </span>
            <span>vs. período anterior</span>
          </>
        )}
      </div>
    </>
  )
}

function ActivityRow({ item }: { item: Activity }) {
  const Icon = activityIcons[item.kind]
  const body = (
    <>
      <span className={`activity-icon activity-icon--${item.kind}`}>
        <Icon size={15} />
      </span>
      <span className="activity-copy">
        <strong>{item.title}</strong>
        <span>{item.description}</span>
      </span>
      <time dateTime={item.createdAt}>{formatRelative(item.createdAt)}</time>
    </>
  )
  return (
    <li>
      {isActivityTarget(item.target) ? (
        <Link to={item.target} className="activity-row">
          {body}
        </Link>
      ) : (
        <div className="activity-row">{body}</div>
      )}
    </li>
  )
}

function RecentPanels({ data, canViewPlans }: { data: Dashboard; canViewPlans: boolean }) {
  return (
    <div className="dashboard-grid dashboard-grid--lower">
      <section className="panel recent-panel" aria-labelledby="recent-title">
        <div className="panel-heading">
          <div>
            <h2 id="recent-title">Planogramas recentes</h2>
            <p>Últimos planogramas atualizados no seu workspace</p>
          </div>
          {canViewPlans && (
            <Link className="panel-link" to="/planogramas">
              Ver todos <ArrowRight size={15} />
            </Link>
          )}
        </div>
        {data.recent.length ? (
          <div className="table-scroll">
            <table className="data-table recent-table">
              <thead>
                <tr>
                  <th>Planograma</th>
                  <th>Status</th>
                  <th>Responsável</th>
                  <th>Atualização</th>
                  <th>
                    <span className="sr-only">Abrir</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.recent.map((item) => (
                  <tr key={item.id}>
                    <td>
                      <div className="recent-name">
                        <span className="recent-icon">
                          <LayoutGrid size={16} />
                        </span>
                        <span>
                          {canViewPlans ? (
                            <Link to={`/planogramas/${item.id}`}>{item.name}</Link>
                          ) : (
                            <strong>{item.name}</strong>
                          )}
                          <small>
                            {item.code} <span aria-hidden="true">·</span> {item.category}
                          </small>
                        </span>
                      </div>
                    </td>
                    <td>
                      <PlanogramBadge status={item.status} />
                    </td>
                    <td>
                      <span className="cell-owner">
                        <span className="avatar avatar--small">{initials(item.owner)}</span>
                        <span>{item.owner}</span>
                      </span>
                    </td>
                    <td>
                      <time dateTime={item.updatedAt}>{formatDate(item.updatedAt)}</time>
                    </td>
                    <td>
                      {canViewPlans && (
                        <Link
                          className="table-action"
                          to={`/planogramas/${item.id}`}
                          aria-label={`Abrir ${item.name}`}
                        >
                          <ChevronRight size={16} />
                        </Link>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <EmptyState>Nenhum planograma recente para estes filtros.</EmptyState>
        )}
      </section>
      <section className="panel activity-panel" aria-labelledby="activity-title">
        <div className="panel-heading">
          <div>
            <h2 id="activity-title">Atividade recente</h2>
            <p>Movimentações do workspace</p>
          </div>
          <Link className="panel-link" to="/notificacoes" aria-label="Ver todas as atividades">
            <ArrowRight size={16} />
          </Link>
        </div>
        {data.activity.length ? (
          <ul>
            {data.activity.map((item) => (
              <ActivityRow key={item.id} item={item} />
            ))}
          </ul>
        ) : (
          <EmptyState>Sem atividades no período.</EmptyState>
        )}
      </section>
    </div>
  )
}

export default function DashboardPage() {
  const [filters, setFilters] = useState<Filters>({ days: 30 })
  const [series, setSeries] = useState('all')
  const membership = useMembership()
  const operator = membership?.role === 'operator' || membership?.role === 'store-manager'
  const canViewPlans = Boolean(membership?.permissions.includes('PLANOGRAM_VIEW'))
  const canViewPublications = Boolean(membership?.permissions.includes('PUBLICATION_VIEW'))
  const workspace = useCompanyQuery(['context'], workspaceApi.context, false)
  const dashboard = useCompanyQuery(['dashboard', filters], (scope, signal) =>
    workspaceApi.dashboard(scope, filters, signal),
  )
  const data = dashboard.data

  return (
    <div className="dashboard page-container">
      <div className="page-heading">
        <div>
          <h1>{operator ? 'Visão da loja' : 'Visão geral'}</h1>
          <p>
            {operator
              ? 'Acompanhe as publicações e execuções das suas lojas.'
              : 'Acompanhe os indicadores e a atividade da sua operação.'}
          </p>
        </div>
        <div className="page-heading__actions">
          <PeriodSelect value={filters.days} change={(days) => setFilters({ ...filters, days })} />
          {canViewPlans && !operator && (
            <Link className="button button--primary" to="/planogramas">
              <LayoutGrid size={16} /> Ver planogramas
            </Link>
          )}
          {operator && canViewPublications && (
            <Link className="button button--primary" to="/publicacoes">
              <Send size={16} /> Ver publicações
            </Link>
          )}
        </div>
      </div>
      <DashboardFilters
        filters={filters}
        change={setFilters}
        data={workspace.data}
        updatedAt={data?.updatedAt}
        refresh={() => {
          void dashboard.refetch()
          void workspace.refetch()
        }}
        fetching={dashboard.isFetching || workspace.isFetching}
      />
      {workspace.isError && (
        <ErrorState error={workspace.error} retry={() => void workspace.refetch()} />
      )}
      {dashboard.isError ? (
        <ErrorState error={dashboard.error} retry={() => void dashboard.refetch()} />
      ) : !data ? (
        <div className="dashboard-loading" role="status">
          <span className="sr-only">Carregando indicadores</span>
          <div className="kpi-grid">
            {metricCards.map(({ key }) => (
              <div key={key} className="panel skeleton kpi" />
            ))}
          </div>
          <div className="dashboard-grid">
            <div className="panel skeleton chart-panel" />
            <div className="panel skeleton chart-panel" />
          </div>
        </div>
      ) : (
        <>
          <div className="kpi-grid" aria-label="Indicadores operacionais">
            {metricCards.map(({ key, title, icon: Icon, tone }) => (
              <section key={key} className="panel kpi">
                <div className="kpi-heading">
                  <span className={`kpi-icon kpi-icon--${tone}`}>
                    <Icon size={17} />
                  </span>
                  <h2>{title}</h2>
                </div>
                <MetricValue
                  metric={data.metrics[key]}
                  percentage={key === 'compliance'}
                  inverse={key === 'pending'}
                />
              </section>
            ))}
          </div>
          <div className="dashboard-grid">
            <ExecutionChart trend={data.trend} series={series} change={setSeries} />
            <DistributionChart distribution={data.distribution} />
          </div>
          <RecentPanels data={data} canViewPlans={canViewPlans} />
          {!operator && (
            <details className="panel attention-panel">
              <summary>
                Outros indicadores <Badge>{Object.keys(data.attention).length} indicadores</Badge>
              </summary>
              <dl>
                {Object.entries(data.attention).map(([label, value]) => (
                  <div key={label}>
                    <dt>{label}</dt>
                    <dd>{number.format(value)}</dd>
                  </div>
                ))}
              </dl>
            </details>
          )}
        </>
      )}
    </div>
  )
}
