import { useState } from 'react'
import type { RefObject } from 'react'
import { GripVertical, Plus, Trash2 } from 'lucide-react'
import { formatDimensions } from '../../app/config/locale'
import { ListToolbar, Pagination } from '../../components/tables/list-tools'
import { useListControls } from '../../components/tables/use-list-controls'
import { Busy, Button, EmptyState, ErrorState, Select } from '../../components/ui/controls'
import type { Product } from '../../contracts/operations'
import { maxPlacementCount } from '../../contracts/planning'
import type { Placement } from '../../contracts/planning'
import type { shelfIndex } from '../../engine/planogram'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { operationsApi } from '../../services/api/operations'
import type { CatalogDrag } from './PlanogramStage'
import { ProductPhoto } from './ProductPhoto'

type Shelves = ReturnType<typeof shelfIndex>

function ShelfOptions({ shelves }: { shelves: Shelves }) {
  return [...shelves].map(([id, { module, shelf }]) => (
    <option value={id} key={id}>
      {module.name} · {shelf.name} ({shelf.elevation} mm)
    </option>
  ))
}

export function EditorCatalog({
  category,
  shelves,
  shelfId,
  setShelf,
  add,
  drag,
  editable,
  issue,
}: {
  category?: string
  shelves: Shelves
  shelfId: string
  setShelf: (id: string) => void
  add: (product: Product) => void
  drag: RefObject<CatalogDrag | null>
  editable: boolean
  issue?: string
}) {
  const controls = useListControls()
  const filters = { ...controls.filters, category, status: 'active', pageSize: 5 }
  const query = useCompanyQuery(
    ['editor-products', filters],
    (scope, signal) => operationsApi.products(scope, filters, signal),
    false,
  )
  return (
    <section className="panel planogram-catalog" aria-labelledby="editor-products">
      <div className="panel-heading">
        <div>
          <h2 id="editor-products">Produtos</h2>
          {editable && shelves.size > 0 && <p>Arraste um produto até a prateleira.</p>}
        </div>
      </div>
      <div className="store-form">
        {editable && shelves.size > 0 && (
          <label>
            Prateleira de destino
            <Select value={shelfId} onChange={(event) => setShelf(event.target.value)}>
              <ShelfOptions shelves={shelves} />
            </Select>
          </label>
        )}
        <ListToolbar controls={controls} searchLabel="Pesquisar produtos" />
        {issue && (
          <p className="alert" role="alert">
            {issue}
          </p>
        )}
      </div>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !query.data ? (
        <Busy />
      ) : !query.data.items.length ? (
        <EmptyState>Nenhum produto ativo encontrado.</EmptyState>
      ) : (
        <>
          <ul className="planogram-product-list">
            {query.data.items.map((item) => {
              const draggable = editable && Boolean(item.dimensions) && shelves.size > 0
              return (
                <li
                  key={item.id}
                  data-draggable={draggable}
                  title={
                    !item.dimensions && editable
                      ? 'Cadastre as dimensões no produto para adicioná-lo.'
                      : undefined
                  }
                  onPointerDown={(event) => {
                    const target = event.target as Element
                    if (
                      draggable &&
                      !target.closest('button') &&
                      (event.pointerType === 'mouse' || target.closest('.planogram-product-grip'))
                    )
                      drag.current?.start(event, item)
                  }}
                  onPointerMove={(event) => drag.current?.move(event)}
                  onPointerUp={(event) => drag.current?.end(event)}
                  onPointerCancel={(event) => drag.current?.cancel(event)}
                  onLostPointerCapture={(event) => drag.current?.cancel(event)}
                >
                  {draggable && (
                    <span
                      className="planogram-product-grip"
                      title="Arrastar para o desenho"
                      aria-hidden="true"
                    >
                      <GripVertical size={16} />
                    </span>
                  )}
                  <ProductPhoto productId={item.id} imageId={item.imageId} />
                  <strong className="planogram-product-description">{item.name}</strong>
                  {editable && (
                    <Button
                      aria-label={`Adicionar ${item.name}`}
                      disabled={!item.dimensions || !shelfId}
                      onClick={() => add(item)}
                    >
                      <Plus size={16} />
                    </Button>
                  )}
                </li>
              )
            })}
          </ul>
          {query.data.total > query.data.pageSize && (
            <Pagination result={query.data} change={controls.setPage} showRange={false} />
          )}
        </>
      )}
    </section>
  )
}

const numericProperties = [
  ['x', 'Posição horizontal (mm)'],
  ['facings', 'Frentes'],
  ['rows', 'Fileiras em profundidade'],
  ['stacks', 'Unidades empilhadas'],
] as const

function PlacementForm({
  value,
  shelves,
  apply,
  remove,
}: {
  value: Placement
  shelves: Shelves
  apply: (placement: Placement) => void
  remove: () => void
}) {
  const [fields, setFields] = useState(value)
  return (
    <form
      className="store-form"
      onSubmit={(event) => {
        event.preventDefault()
        apply(fields)
      }}
    >
      <label>
        Prateleira da exposição
        <Select
          value={fields.shelfId}
          onChange={(event) => setFields({ ...fields, shelfId: event.target.value, x: 0 })}
        >
          <ShelfOptions shelves={shelves} />
        </Select>
      </label>
      <label>
        Orientação
        <Select
          value={fields.rotation}
          onChange={(event) =>
            setFields({ ...fields, rotation: event.target.value === '90' ? 90 : 0 })
          }
        >
          <option value="0">Frontal (0°)</option>
          <option value="90">Lateral (90°)</option>
        </Select>
      </label>
      <div className="planogram-properties__grid">
        {numericProperties.map(([key, label]) => (
          <label key={key}>
            {label}
            <input
              className="field-input"
              type="number"
              required
              value={Number.isFinite(fields[key]) ? fields[key] : ''}
              min={key === 'x' ? 0 : 1}
              max={key === 'x' ? 30000 : maxPlacementCount}
              step={key === 'x' ? 0.01 : 1}
              onChange={(event) =>
                setFields({ ...fields, [key]: event.currentTarget.valueAsNumber })
              }
            />
          </label>
        ))}
      </div>
      <Button type="submit" variant="primary">
        Aplicar alterações
      </Button>
      <Button onClick={remove}>
        <Trash2 size={16} /> Remover exposição
      </Button>
    </form>
  )
}

export function EditorInspector({
  placements,
  selected,
  shelves,
  editable,
  select,
  apply,
  remove,
  issue,
}: {
  placements: Placement[]
  selected?: Placement
  shelves: Shelves
  editable: boolean
  select: (id: string) => void
  apply?: (item: Placement) => void
  remove?: (id: string) => void
  issue?: string
}) {
  const units = selected ? selected.facings * selected.rows * selected.stacks : 0
  return (
    <section className="panel planogram-properties" aria-labelledby="editor-properties">
      <div className="panel-heading">
        <h2 id="editor-properties">Propriedades</h2>
      </div>
      {!placements.length ? (
        <EmptyState>Adicione um produto para editar sua exposição.</EmptyState>
      ) : (
        <>
          <div className="store-form">
            <label>
              Exposição em edição
              <Select value={selected?.id ?? ''} onChange={(event) => select(event.target.value)}>
                <option value="">Selecione uma exposição</option>
                {placements.map((item, index) => (
                  <option value={item.id} key={item.id}>
                    {index + 1}. {item.product.name}
                  </option>
                ))}
              </Select>
            </label>
            {selected && (
              <div className="planogram-selection">
                <strong>{selected.product.name}</strong>
                <p>
                  {selected.product.sku} · {formatDimensions(selected.product.dimensions)}
                </p>
                <p>
                  {units} {units === 1 ? 'unidade' : 'unidades'} na exposição
                </p>
              </div>
            )}
            {issue && (
              <p className="alert" role="alert">
                {issue}
              </p>
            )}
          </div>
          {selected && editable && apply && remove && (
            <PlacementForm
              key={JSON.stringify(selected)}
              value={selected}
              shelves={shelves}
              apply={apply}
              remove={() => remove(selected.id)}
            />
          )}
        </>
      )}
    </section>
  )
}
