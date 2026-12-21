import { useState } from 'react'
import {
  CalendarDays,
  ChevronDown,
  Filter,
  RefreshCw,
  SlidersHorizontal,
  Store,
  X,
} from 'lucide-react'
import { Button, IconButton, Popover, Select } from '../../components/ui/controls'
import type { DashboardFilters as Filters, Workspace } from '../../contracts/workspace'
import { formatDateTime, formatTime } from '../../app/config/locale'
import { useWorkspace } from '../../stores/workspace'

export function PeriodSelect({
  value,
  change,
}: {
  value: Filters['days']
  change: (value: Filters['days']) => void
}) {
  return (
    <div className="period-select">
      <CalendarDays size={16} />
      <Select
        aria-label="Período"
        value={value}
        onChange={(event) => change(Number(event.target.value) as Filters['days'])}
      >
        <option value={7}>Últimos 7 dias</option>
        <option value={30}>Últimos 30 dias</option>
        <option value={90}>Últimos 90 dias</option>
      </Select>
    </div>
  )
}

export function DashboardFilters({
  filters,
  change,
  data,
  updatedAt,
  refresh,
  fetching,
}: {
  filters: Filters
  change: (filters: Filters) => void
  data?: Workspace
  updatedAt?: string
  refresh: () => void
  fetching: boolean
}) {
  const storeIds = useWorkspace((state) => state.storeIds)
  const setStores = useWorkspace((state) => state.setStores)
  const [storeSearch, setStoreSearch] = useState('')
  const setFilter = (key: keyof Omit<Filters, 'days'>, value: string) =>
    change({ ...filters, [key]: value || undefined })
  const regions = [...new Set(data?.stores.map((store) => store.region))].sort()
  const banners = [...new Set(data?.stores.map((store) => store.banner))].sort()
  const hasFilters = Boolean(
    storeIds.length ||
    filters.region ||
    filters.cluster ||
    filters.category ||
    filters.banner ||
    filters.owner,
  )
  const stores =
    data?.stores.filter(
      (store) =>
        store.active &&
        store.name.toLocaleLowerCase('pt-BR').includes(storeSearch.toLocaleLowerCase('pt-BR')),
    ) ?? []

  return (
    <div className="filter-bar" aria-label="Filtros do painel">
      <div className="filter-bar__controls">
        <span className="filter-caption">
          <Filter size={15} /> Filtros
        </span>
        <Popover
          label="Selecionar lojas"
          className="filter-popover store-popover"
          opener={
            <>
              <Store size={15} />
              {storeIds.length
                ? `${storeIds.length} ${storeIds.length === 1 ? 'loja' : 'lojas'}`
                : 'Todas as lojas'}
              <ChevronDown size={13} />
            </>
          }
        >
          {(close) => (
            <>
              <span className="popover__heading">Lojas do contexto</span>
              <input
                className="field-input store-search"
                aria-label="Buscar loja"
                placeholder="Buscar loja…"
                value={storeSearch}
                onChange={(event) => setStoreSearch(event.target.value)}
              />
              <div className="store-choices">
                {stores.map((store) => (
                  <label key={store.id}>
                    <input
                      type="checkbox"
                      checked={storeIds.includes(store.id)}
                      onChange={(event) =>
                        setStores(
                          event.target.checked
                            ? [...storeIds, store.id]
                            : storeIds.filter((id) => id !== store.id),
                        )
                      }
                    />
                    <span>{store.name}</span>
                  </label>
                ))}
                {!stores.length && <p>Nenhuma loja encontrada.</p>}
              </div>
              <div className="popover__actions">
                <Button
                  variant="ghost"
                  onClick={() => {
                    setStores([])
                    setStoreSearch('')
                  }}
                >
                  Limpar
                </Button>
                <Button variant="primary" onClick={close}>
                  Concluir
                </Button>
              </div>
            </>
          )}
        </Popover>
        <Select
          aria-label="Regional"
          value={filters.region ?? ''}
          onChange={(event) => setFilter('region', event.target.value)}
        >
          <option value="">Regional</option>
          {regions.map((region) => (
            <option key={region}>{region}</option>
          ))}
        </Select>
        <Select
          aria-label="Cluster"
          value={filters.cluster ?? ''}
          onChange={(event) => setFilter('cluster', event.target.value)}
        >
          <option value="">Cluster</option>
          {data?.clusters.map((cluster) => (
            <option key={cluster.id} value={cluster.id}>
              {cluster.name}
            </option>
          ))}
        </Select>
        <Select
          aria-label="Categoria"
          value={filters.category ?? ''}
          onChange={(event) => setFilter('category', event.target.value)}
        >
          <option value="">Categoria</option>
          {data?.categories.map((category) => (
            <option key={category}>{category}</option>
          ))}
        </Select>
        <Popover
          label="Mais filtros"
          className="filter-popover more-filters"
          opener={
            <>
              <SlidersHorizontal size={15} /> <span>Mais filtros</span>
              {(filters.owner || filters.banner) && <i className="active-dot" />}
            </>
          }
        >
          {(close) => (
            <>
              <span className="popover__heading">Mais filtros</span>
              <div className="extra-filters">
                <label>
                  Bandeira
                  <Select
                    value={filters.banner ?? ''}
                    onChange={(event) => setFilter('banner', event.target.value)}
                  >
                    <option value="">Todas</option>
                    {banners.map((banner) => (
                      <option key={banner}>{banner}</option>
                    ))}
                  </Select>
                </label>
                <label>
                  Responsável
                  <Select
                    value={filters.owner ?? ''}
                    onChange={(event) => setFilter('owner', event.target.value)}
                  >
                    <option value="">Todos</option>
                    {data?.owners.map((owner) => (
                      <option key={owner}>{owner}</option>
                    ))}
                  </Select>
                </label>
              </div>
              <div className="popover__actions">
                <Button variant="primary" onClick={close}>
                  Concluir
                </Button>
              </div>
            </>
          )}
        </Popover>
        {hasFilters && (
          <IconButton
            label="Limpar todos os filtros"
            onClick={() => {
              setStores([])
              change({ days: filters.days })
            }}
          >
            <X size={16} />
          </IconButton>
        )}
      </div>
      <div className="data-update">
        {updatedAt && (
          <time dateTime={updatedAt} title={formatDateTime(updatedAt)}>
            Atualizado às {formatTime(updatedAt)}
          </time>
        )}
        <IconButton label="Atualizar indicadores" onClick={refresh} disabled={fetching}>
          <RefreshCw size={14} className={fetching ? 'spin' : undefined} />
        </IconButton>
      </div>
    </div>
  )
}
