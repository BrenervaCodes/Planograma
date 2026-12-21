import type { ReactNode } from 'react'
import type { UseQueryResult } from '@tanstack/react-query'
import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react'
import type { Page } from '../../contracts/workspace'
import { Busy, EmptyState, ErrorState } from '../ui/controls'
import { Pagination } from './list-tools'

export interface Column<T> {
  title: string
  cell: (row: T) => ReactNode
  sort?: { direction?: 'ascending' | 'descending'; change: () => void }
}

export function PagedTable<T>({
  label,
  query,
  columns,
  rowKey,
  onPageChange,
  empty,
  children,
}: {
  label: string
  query: UseQueryResult<Page<T>>
  columns: Column<T>[]
  rowKey: (row: T) => string
  onPageChange: (page: number) => void
  empty?: string
  children?: ReactNode
}) {
  const { data, error, isError, refetch } = query
  return (
    <section className="panel list-panel detail-panel" aria-label={label}>
      {children}
      {isError ? (
        <ErrorState error={error} retry={() => void refetch()} />
      ) : !data ? (
        <Busy />
      ) : (
        <>
          {data.items.length ? (
            <div className="table-scroll">
              <table className="data-table">
                <thead>
                  <tr>
                    {columns.map(({ title, sort }) => {
                      const SortIcon =
                        sort?.direction === 'ascending'
                          ? ArrowUp
                          : sort?.direction === 'descending'
                            ? ArrowDown
                            : ArrowUpDown
                      return (
                        <th
                          key={title}
                          scope="col"
                          aria-label={sort ? title : undefined}
                          aria-sort={sort?.direction}
                        >
                          {sort ? (
                            <button
                              type="button"
                              className="data-table-sort"
                              aria-label={`Ordenar por ${title}`}
                              onClick={sort.change}
                            >
                              {title}
                              <SortIcon size={13} aria-hidden="true" />
                            </button>
                          ) : (
                            title
                          )}
                        </th>
                      )
                    })}
                  </tr>
                </thead>
                <tbody>
                  {data.items.map((row) => (
                    <tr key={rowKey(row)}>
                      {columns.map(({ title, cell }) => (
                        <td key={title}>{cell(row)}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState>{empty}</EmptyState>
          )}
          <Pagination result={data} change={onPageChange} />
        </>
      )}
    </section>
  )
}
