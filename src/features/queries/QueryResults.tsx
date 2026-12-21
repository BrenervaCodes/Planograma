import { Columns3 } from 'lucide-react'
import { Link } from 'react-router-dom'
import type { UseQueryResult } from '@tanstack/react-query'
import { currency, formatDateTime } from '../../app/config/locale'
import { PagedTable } from '../../components/tables/PagedTable'
import { Badge, Button, Popover, Select } from '../../components/ui/controls'
import { productUnits } from '../../contracts/operations'
import type { ProductUnit } from '../../contracts/operations'
import {
  defaultQueryColumns,
  queryColumnLabels,
  queryColumns,
  queryPageSizes,
} from '../../contracts/queries'
import type {
  QueryColumn,
  QueryRequest,
  QueryRow,
  QuerySort,
  QuerySource,
} from '../../contracts/queries'
import type { Page } from '../../contracts/workspace'

const precision = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 2 })

function display(row: QueryRow, column: QueryColumn) {
  const value = row.values[column]
  if (value == null) return '—'
  if (column === 'name' || column === 'sku')
    return (
      <Link className="record-link" to={`/produtos/${encodeURIComponent(row.productId)}`}>
        {String(value)}
      </Link>
    )
  if (column === 'storeName' && row.storeId)
    return (
      <Link className="record-link" to={`/lojas/${encodeURIComponent(row.storeId)}`}>
        {String(value)}
      </Link>
    )
  if (column === 'active')
    return (
      <Badge tone={value === true ? 'green' : 'neutral'}>
        {value === true ? 'Ativo' : 'Inativo'}
      </Badge>
    )
  if (column === 'unit') return productUnits[value as ProductUnit] ?? String(value)
  if (column === 'updatedAt') return formatDateTime(String(value))
  if (typeof value === 'number')
    return column === 'price' ? currency.format(value) : precision.format(value)
  return String(value)
}

function QueryColumnPicker({
  source,
  columns,
  change,
}: {
  source: QuerySource
  columns: QueryColumn[]
  change: (columns: QueryColumn[]) => void
}) {
  const available = queryColumns[source]
  return (
    <Popover
      className="query-column-picker"
      label="Selecionar colunas"
      opener={
        <>
          <Columns3 size={15} aria-hidden="true" /> Colunas{' '}
          <span className="query-column-count">{columns.length}</span>
        </>
      }
    >
      {(close) => (
        <>
          <div className="popover__heading">Colunas do resultado</div>
          <div className="query-popover-options" role="group" aria-label="Colunas disponíveis">
            {available.map((column) => (
              <label key={column} className="query-checkbox">
                <input
                  type="checkbox"
                  checked={columns.includes(column)}
                  disabled={columns.length === 1 && columns.includes(column)}
                  onChange={(event) =>
                    change(
                      event.target.checked
                        ? available.filter((item) => item === column || columns.includes(item))
                        : columns.filter((item) => item !== column),
                    )
                  }
                />
                {queryColumnLabels[column]}
              </label>
            ))}
          </div>
          <div className="popover__actions">
            <Button variant="ghost" onClick={() => change([...defaultQueryColumns[source]])}>
              Restaurar padrão
            </Button>
            <Button onClick={close}>Fechar colunas</Button>
          </div>
        </>
      )}
    </Popover>
  )
}

export function QueryResults({
  config,
  query,
  change,
}: {
  config: QueryRequest
  query: UseQueryResult<Page<QueryRow>>
  change: (config: QueryRequest) => void
}) {
  function sortBy(sort: QuerySort) {
    change({ ...config, sort, page: 1 })
  }
  return (
    <PagedTable<QueryRow>
      label="Resultados da consulta"
      query={query}
      onPageChange={(page) => change({ ...config, page })}
      rowKey={(row) => row.id}
      columns={config.columns.map((column) => ({
        title: queryColumnLabels[column],
        cell: (row: QueryRow) => display(row, column),
        sort: {
          direction:
            config.sort.column === column
              ? config.sort.direction === 'asc'
                ? 'ascending'
                : 'descending'
              : undefined,
          change: () =>
            sortBy({
              column,
              direction:
                config.sort.column === column && config.sort.direction === 'asc' ? 'desc' : 'asc',
            }),
        },
      }))}
      empty="Nenhum registro corresponde aos filtros aplicados."
    >
      <div className="panel-heading">
        <div>
          <h2>{config.source === 'products' ? 'Produtos encontrados' : 'Sortimento por loja'}</h2>
          {config.source === 'assortment' && <p>Cada linha representa um SKU em uma loja.</p>}
        </div>
      </div>
      <div className="list-toolbar query-results-tools">
        <QueryColumnPicker
          source={config.source}
          columns={config.columns}
          change={(columns) => change({ ...config, columns })}
        />
        <label>
          Ordenar por
          <Select
            value={config.sort.column}
            onChange={(event) =>
              sortBy({ ...config.sort, column: event.target.value as QueryColumn })
            }
          >
            {queryColumns[config.source].map((column) => (
              <option key={column} value={column}>
                {queryColumnLabels[column]}
              </option>
            ))}
          </Select>
        </label>
        <label>
          Direção
          <Select
            value={config.sort.direction}
            onChange={(event) =>
              sortBy({ ...config.sort, direction: event.target.value as QuerySort['direction'] })
            }
          >
            <option value="asc">Crescente</option>
            <option value="desc">Decrescente</option>
          </Select>
        </label>
        <label>
          Linhas por página
          <Select
            value={config.pageSize}
            onChange={(event) =>
              change({ ...config, page: 1, pageSize: Number(event.target.value) })
            }
          >
            {queryPageSizes.map((size) => (
              <option key={size} value={size}>
                {size}
              </option>
            ))}
          </Select>
        </label>
      </div>
    </PagedTable>
  )
}
