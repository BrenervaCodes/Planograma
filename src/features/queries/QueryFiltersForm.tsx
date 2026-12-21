import { useState } from 'react'
import { Search, SlidersHorizontal, Store } from 'lucide-react'
import { Button, Popover, Select } from '../../components/ui/controls'
import type { QueryFilters, QueryOptions, QuerySource } from '../../contracts/queries'

function queryMatch(value: string) {
  return value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLocaleLowerCase('pt-BR')
}

function StoreFilter({
  stores,
  selected,
  change,
}: {
  stores: QueryOptions['stores']
  selected: string[]
  change: (ids: string[]) => void
}) {
  const [search, setSearch] = useState('')
  const visible = stores.filter((store) =>
    queryMatch(`${store.name} ${store.code}`).includes(queryMatch(search.trim())),
  )
  return (
    <Popover
      className="query-store-picker"
      label="Selecionar lojas da consulta"
      opener={
        <>
          <Store size={15} aria-hidden="true" />{' '}
          {selected.length
            ? `${selected.length} ${selected.length === 1 ? 'loja selecionada' : 'lojas selecionadas'}`
            : 'Todas as lojas do escopo'}
        </>
      }
    >
      {(close) => (
        <>
          <div className="query-popover-search">
            <label className="input-with-icon">
              <Search size={15} aria-hidden="true" />
              <input
                placeholder="Buscar loja…"
                aria-label="Buscar loja para consulta"
                type="search"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
            </label>
          </div>
          <div className="query-popover-options" role="group" aria-label="Lojas disponíveis">
            {visible.map((store) => (
              <label key={store.id} className="query-checkbox">
                <input
                  type="checkbox"
                  checked={selected.includes(store.id)}
                  onChange={(event) =>
                    change(
                      event.target.checked
                        ? [...selected, store.id]
                        : selected.filter((id) => id !== store.id),
                    )
                  }
                />
                <span>
                  {store.name}
                  <small>{store.code}</small>
                </span>
              </label>
            ))}
            {!visible.length && <p className="query-no-stores">Nenhuma loja encontrada.</p>}
          </div>
          <div className="popover__actions">
            <Button variant="ghost" onClick={() => change([])} disabled={!selected.length}>
              Limpar seleção
            </Button>
            <Button onClick={close}>Fechar seleção</Button>
          </div>
        </>
      )}
    </Popover>
  )
}

export function QueryFiltersForm({
  source,
  initialFilters,
  options,
  workspaceCount,
  apply,
}: {
  source: QuerySource
  initialFilters: QueryFilters
  options?: QueryOptions
  workspaceCount: number
  apply: (filters: QueryFilters) => void
}) {
  const [draft, setDraft] = useState(initialFilters)
  const [message, setMessage] = useState('')
  const assortment = source === 'assortment'
  function set<K extends keyof QueryFilters>(key: K, value: QueryFilters[K]) {
    setDraft((current) => ({ ...current, [key]: value }))
    setMessage('')
  }
  return (
    <section className="panel detail-panel" aria-labelledby="query-filters-title">
      <div className="panel-heading">
        <div>
          <h2 id="query-filters-title">Filtros</h2>
          {assortment && workspaceCount > 0 && (
            <p>
              O workspace limita o sortimento{' '}
              {workspaceCount === 1 ? 'a uma loja' : `a ${workspaceCount} lojas`}.
            </p>
          )}
        </div>
      </div>
      <form
        className="store-form query-filters"
        onSubmit={(event) => {
          event.preventDefault()
          if (
            draft.minPrice !== undefined &&
            draft.maxPrice !== undefined &&
            draft.minPrice > draft.maxPrice
          ) {
            setMessage('O preço mínimo deve ser menor ou igual ao máximo.')
            return
          }
          apply({
            ...draft,
            search: draft.search?.trim() || undefined,
            storeIds: draft.storeIds?.length ? [...draft.storeIds].sort() : undefined,
          })
        }}
      >
        {message && (
          <p className="alert" role="alert">
            {message}
          </p>
        )}
        <div className="query-filters-grid">
          <label>
            Busca
            <span className="input-with-icon">
              <Search size={15} aria-hidden="true" />
              <input
                type="search"
                placeholder="SKU, GTIN ou produto…"
                maxLength={200}
                value={draft.search ?? ''}
                onChange={(event) => set('search', event.target.value || undefined)}
              />
            </span>
          </label>
          <label>
            Categoria
            <Select
              value={draft.category ?? ''}
              onChange={(event) => set('category', event.target.value || undefined)}
            >
              <option value="">Todas</option>
              {options?.categories.map((value) => (
                <option key={value}>{value}</option>
              ))}
            </Select>
          </label>
          <label>
            Marca
            <Select
              value={draft.brand ?? ''}
              onChange={(event) => set('brand', event.target.value || undefined)}
            >
              <option value="">Todas</option>
              {options?.brands.map((value) => (
                <option key={value}>{value}</option>
              ))}
            </Select>
          </label>
          <label>
            Situação
            <Select
              value={draft.status ?? ''}
              onChange={(event) =>
                set('status', (event.target.value as QueryFilters['status']) || undefined)
              }
            >
              <option value="">Todas</option>
              <option value="active">Ativos</option>
              <option value="inactive">Inativos</option>
            </Select>
          </label>
          {assortment ? (
            <>
              <div className="query-filter-field">
                <span>Lojas</span>
                <StoreFilter
                  stores={options?.stores ?? []}
                  selected={draft.storeIds ?? []}
                  change={(ids) => set('storeIds', ids)}
                />
              </div>
              <label>
                Disponibilidade
                <Select
                  value={draft.stock ?? ''}
                  onChange={(event) =>
                    set('stock', (event.target.value as QueryFilters['stock']) || undefined)
                  }
                >
                  <option value="">Todas</option>
                  <option value="in_stock">Em estoque</option>
                  <option value="out_of_stock">Sem estoque</option>
                </Select>
              </label>
              <label>
                Preço mínimo (R$)
                <input
                  className="field-input"
                  type="number"
                  min="0"
                  step="0.01"
                  value={draft.minPrice ?? ''}
                  onChange={(event) =>
                    set(
                      'minPrice',
                      event.target.value === '' ? undefined : event.target.valueAsNumber,
                    )
                  }
                />
              </label>
              <label>
                Preço máximo (R$)
                <input
                  className="field-input"
                  type="number"
                  min="0"
                  step="0.01"
                  value={draft.maxPrice ?? ''}
                  onChange={(event) =>
                    set(
                      'maxPrice',
                      event.target.value === '' ? undefined : event.target.valueAsNumber,
                    )
                  }
                />
              </label>
            </>
          ) : (
            <>
              <label>
                Fornecedor
                <Select
                  value={draft.supplier ?? ''}
                  onChange={(event) => set('supplier', event.target.value || undefined)}
                >
                  <option value="">Todos</option>
                  {options?.suppliers.map((value) => (
                    <option key={value}>{value}</option>
                  ))}
                </Select>
              </label>
              <label>
                Dimensões
                <Select
                  value={draft.dimensions ?? ''}
                  onChange={(event) =>
                    set(
                      'dimensions',
                      (event.target.value as QueryFilters['dimensions']) || undefined,
                    )
                  }
                >
                  <option value="">Todas</option>
                  <option value="complete">Com dimensões</option>
                  <option value="missing">Sem dimensões</option>
                </Select>
              </label>
            </>
          )}
        </div>
        <div className="form-actions">
          <Button
            variant="ghost"
            onClick={() => {
              setDraft({})
              setMessage('')
              apply({})
            }}
          >
            Limpar filtros
          </Button>
          <Button type="submit" variant="primary">
            <SlidersHorizontal size={15} aria-hidden="true" /> Aplicar filtros
          </Button>
        </div>
      </form>
    </section>
  )
}
