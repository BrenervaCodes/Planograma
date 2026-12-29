import type { ReactNode } from 'react'
import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { Button, Select } from '../ui/controls'
import type { Page } from '../../contracts/workspace'
import type { useListControls } from './use-list-controls'

export function ListToolbar({
  controls,
  options,
  searchLabel = 'Pesquisar registros',
  children,
}: {
  controls: ReturnType<typeof useListControls>
  options?: Readonly<Record<string, string>>
  searchLabel?: string
  children?: ReactNode
}) {
  return (
    <div className="list-toolbar">
      <label className="input-with-icon">
        <Search size={16} />
        <input
          type="search"
          value={controls.text}
          onChange={(event) => controls.setText(event.target.value)}
          aria-label={searchLabel}
          placeholder={`${searchLabel}…`}
        />
      </label>
      {options && (
        <Select
          aria-label="Filtrar por status"
          value={controls.filters.status}
          onChange={(event) => controls.setStatus(event.target.value)}
        >
          <option value="">Todos os status</option>
          {Object.entries(options).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>
      )}
      {children}
    </div>
  )
}

export function Pagination({
  result,
  change,
  showRange = true,
}: {
  result: Page<unknown>
  change: (page: number) => void
  showRange?: boolean
}) {
  const start = result.total ? (result.page - 1) * result.pageSize + 1 : 0
  const end = Math.min(result.total, result.page * result.pageSize)
  const pages = Math.max(1, Math.ceil(result.total / result.pageSize))
  return (
    <div className="pagination">
      {showRange && (
        <span>
          {start}–{end} de {result.total} registros
        </span>
      )}
      <div>
        <Button
          aria-label="Página anterior"
          disabled={result.page <= 1}
          onClick={() => change(result.page - 1)}
        >
          <ChevronLeft size={15} />
        </Button>
        <span>
          Página {result.page} de {pages}
        </span>
        <Button
          aria-label="Próxima página"
          disabled={result.page >= pages}
          onClick={() => change(result.page + 1)}
        >
          <ChevronRight size={15} />
        </Button>
      </div>
    </div>
  )
}
