import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { Select } from '../../components/ui/controls'
import type { Dashboard, DashboardPoint, PlanogramStatus } from '../../contracts/workspace'
import { number } from '../../app/config/locale'

const segments: { key: PlanogramStatus; label: string; color: string }[] = [
  { key: 'published', label: 'Publicados', color: '#247554' },
  { key: 'review', label: 'Em aprovação', color: '#a9d3b2' },
  { key: 'approved', label: 'Aprovados', color: '#657ad3' },
  { key: 'draft', label: 'Em edição', color: '#e4b96b' },
  { key: 'executed', label: 'Executados', color: '#a2b3ce' },
]

export function ExecutionChart({
  trend,
  series,
  change,
}: {
  trend: DashboardPoint[]
  series: string
  change: (series: string) => void
}) {
  const active = (id: string) => series === 'all' || series === id
  return (
    <section className="panel chart-panel" aria-labelledby="chart-title">
      <div className="panel-heading">
        <div>
          <h2 id="chart-title">Evolução das execuções</h2>
          <p>Execuções planejadas e concluídas no período</p>
        </div>
        <Select
          aria-label="Séries do gráfico"
          value={series}
          onChange={(event) => change(event.target.value)}
        >
          <option value="all">Todas as séries</option>
          <option value="completed">Concluídas</option>
          <option value="scheduled">Planejadas</option>
        </Select>
      </div>
      <div className="trend-chart">
        <ResponsiveContainer width="100%" height="100%" minWidth={0}>
          <AreaChart
            data={trend}
            margin={{ top: 13, right: 13, bottom: 1, left: -24 }}
            accessibilityLayer
          >
            <CartesianGrid vertical={false} stroke="#e9eeeb" strokeDasharray="3 4" />
            <XAxis
              dataKey="label"
              minTickGap={29}
              tickMargin={11}
              tickLine={false}
              axisLine={false}
              tick={{ fill: '#657469', fontSize: 11 }}
            />
            <YAxis
              allowDecimals={false}
              tickLine={false}
              axisLine={false}
              tickMargin={9}
              tick={{ fill: '#657469', fontSize: 11 }}
              domain={[0, (max: number) => Math.max(4, Math.ceil(max / 4) * 4)]}
              tickCount={5}
            />
            <Tooltip
              cursor={{ stroke: '#a4bab0', strokeDasharray: '3 3' }}
              contentStyle={{ borderColor: '#dbe7df', borderRadius: 8, fontSize: 12 }}
            />
            {active('scheduled') && (
              <Area
                type="monotone"
                dataKey="scheduled"
                name="Planejadas"
                stroke="#8eac9d"
                strokeWidth={2}
                strokeDasharray="5 4"
                fill="transparent"
                isAnimationActive={false}
              />
            )}
            {active('completed') && (
              <Area
                type="monotone"
                dataKey="completed"
                name="Concluídas"
                stroke="#247554"
                strokeWidth={2.5}
                fill="#dcefe3"
                fillOpacity={0.7}
                isAnimationActive={false}
                activeDot={{ r: 4, stroke: 'white', strokeWidth: 2 }}
              />
            )}
          </AreaChart>
        </ResponsiveContainer>
      </div>
      <div className="chart-legend">
        {active('completed') && (
          <span>
            <i />
            Concluídas
          </span>
        )}
        {active('scheduled') && (
          <span>
            <i className="chart-legend__dashed" />
            Planejadas
          </span>
        )}
      </div>
    </section>
  )
}

export function DistributionChart({ distribution }: { distribution: Dashboard['distribution'] }) {
  const total = Object.values(distribution).reduce((sum, value) => sum + value, 0)
  let offset = 0
  const stops = segments.flatMap(({ key, color }) => {
    const share = total ? (distribution[key] / total) * 100 : 0
    const from = offset
    offset += share
    return share > 0 ? [`${color} ${from}% ${offset}%`] : []
  })
  return (
    <section className="panel chart-panel distribution-panel" aria-labelledby="distribution-title">
      <div className="panel-heading">
        <div>
          <h2 id="distribution-title">Status dos planogramas</h2>
          <p>Distribuição por etapa do fluxo</p>
        </div>
      </div>
      <div className="distribution-body">
        <div
          className="donut"
          style={{ background: stops.length ? `conic-gradient(${stops.join(', ')})` : undefined }}
          aria-label={`${number.format(total)} planogramas no total`}
          role="img"
        >
          <div>
            <strong>{number.format(total)}</strong>
            <span>Planogramas</span>
          </div>
        </div>
        <ul className="donut-legend">
          {segments.map(({ key, label, color }) => (
            <li key={key}>
              <i style={{ backgroundColor: color }} />
              <span>{label}</span>
              <strong>{number.format(distribution[key])}</strong>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}
