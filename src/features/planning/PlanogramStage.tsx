import { useEffect, useImperativeHandle, useLayoutEffect, useRef, useState } from 'react'
import type { KeyboardEvent, PointerEvent, Ref, RefObject } from 'react'
import { GripVertical, Plus } from 'lucide-react'
import { Button } from '../../components/ui/controls'
import type { Product } from '../../contracts/operations'
import type { DraftEquipment, Placement } from '../../contracts/planning'
import { ProductPhoto } from './ProductPhoto'
import { limitStageZoom, stagePixelsPerMillimeter } from './stage-scale'
import {
  catalogPlacement,
  clampPlacementX,
  insertShelfPlacement,
  layoutIssue,
  orderPlacementsVisually,
  placementRectangle,
  reorderShelfPlacements,
  shelfIndex,
  transferShelfPlacements,
} from '../../engine/planogram'

const percent = (value: number, extent: number) => `${(value * 100) / extent}%`
const round = (value: number) => Math.round(value * 100) / 100

export type StructureSelection = { kind: 'module' | 'shelf'; id: string }
export type PlacementSelectionMode = 'replace' | 'toggle' | 'preserve' | 'range' | 'range-add'

type Point = { clientX: number; clientY: number }
type Pan = Point & { pointer: number; scrollLeft: number; scrollTop: number }
type ZoomAnchor = Point & { x: number; y: number; zoom: number }

type Drag = { pointer: number } & Point &
  (
    | { kind: 'module'; id: string }
    | {
        kind: 'placement' | 'catalog'
        item: Placement
        grabX: number
        grabY: number
        ids: string[]
      }
  )

type Preview =
  | { kind: 'module'; target: number }
  | {
      kind: 'reorder' | 'catalog' | 'transfer'
      item: Placement
      placements: Placement[]
      index: number
      issue?: string
      ids?: string[]
    }
  | { kind: 'placement'; item: Placement; issue?: string }

export interface CatalogDrag {
  start: (event: PointerEvent<HTMLLIElement>, product: Product) => void
  move: (event: PointerEvent<HTMLLIElement>) => void
  end: (event: PointerEvent<HTMLLIElement>) => void
  cancel: (event: PointerEvent<HTMLLIElement>) => void
}

interface StageStructure {
  selection: StructureSelection | null
  select: (selection: StructureSelection) => void
  addModule: () => void
  moveModule: (id: string, index: number) => void
  moveShelf: (id: string, delta: number) => void
}

export function PlanogramStage({
  equipment,
  placements,
  shelves,
  selected,
  selectedIds = selected ? [selected] : [],
  cut,
  zoom,
  onZoomChange,
  editable,
  select,
  move,
  transfer,
  reorder,
  catalogDrag,
  viewportRef,
  dropProduct,
  structure,
  report,
  issue,
}: {
  equipment: DraftEquipment
  placements: Placement[]
  shelves: ReturnType<typeof shelfIndex>
  selected: string
  selectedIds?: readonly string[]
  cut?: { ids: readonly string[]; cancel: () => void }
  zoom: number
  onZoomChange?: (zoom: number) => void
  editable: boolean
  select: (id: string, mode?: PlacementSelectionMode) => void
  move?: (id: string, x: number, shelfId: string) => void
  transfer?: (ids: readonly string[], shelfId: string, index: number) => void
  reorder?: (id: string, index: number) => void
  catalogDrag?: Ref<CatalogDrag>
  viewportRef?: RefObject<HTMLDivElement | null>
  dropProduct?: (item: Placement, index: number) => void
  structure?: StageStructure
  report?: (message: string) => void
  issue?: string
}) {
  const canvas = useRef<HTMLDivElement>(null)
  const previousPlacements = useRef(placements)
  const previousPreview = useRef<Preview>(undefined)
  const localViewport = useRef<HTMLDivElement>(null)
  const viewport = viewportRef ?? localViewport
  const drag = useRef<Drag | null>(null)
  const selectingByPointer = useRef(false)
  const pointerMoved = useRef(false)
  const pan = useRef<Pan | null>(null)
  const zoomAnchor = useRef<ZoomAnchor | null>(null)
  const scrollFrame = useRef(0)
  const cursor = useRef<Point | null>(null)
  const [preview, setPreview] = useState<Preview>()
  const [panning, setPanning] = useState(false)
  const { dimensions, modules } = equipment.geometry
  const ordered = [...modules].sort((a, b) => a.x - b.x)
  const scale = (stagePixelsPerMillimeter * zoom) / 100
  const navigable = Boolean(onZoomChange && modules.length)

  useEffect(() => () => cancelAnimationFrame(scrollFrame.current), [])

  useLayoutEffect(() => {
    const previous = previousPlacements.current
    previousPlacements.current = placements
    const transferring = previousPreview.current?.kind === 'transfer'
    previousPreview.current = preview
    const remaining = new Map(placements.map((item) => [item.id, item]))
    const vacated = new Set(
      previous
        .filter((item) => remaining.get(item.id)?.shelfId !== item.shelfId)
        .map((item) => item.shelfId),
    )
    if (
      !vacated.size ||
      transferring ||
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    )
      return

    const animations: Animation[] = []
    for (const item of previous) {
      const next = remaining.get(item.id)
      if (!vacated.has(item.shelfId) || next?.shelfId !== item.shelfId || next.x >= item.x) continue
      const element = canvas.current?.querySelector<HTMLElement>(
        `[data-placement-id="${CSS.escape(item.id)}"]`,
      )
      if (element)
        animations.push(
          element.animate(
            [
              { transform: `translateX(${(item.x - next.x) * scale}px)` },
              { transform: 'translateX(0)' },
            ],
            { duration: 160, easing: 'ease-out' },
          ),
        )
    }
    return () => animations.forEach((animation) => animation.cancel())
  }, [placements, preview, scale])

  useLayoutEffect(() => {
    const drawing = viewport.current
    if (!drawing || !onZoomChange || !navigable) return

    const anchor = zoomAnchor.current
    zoomAnchor.current = null
    const box = anchor && canvas.current?.getBoundingClientRect()
    if (anchor?.zoom === zoom && box) {
      drawing.scrollBy({
        left: box.left + box.width * anchor.x - anchor.clientX,
        top: box.top + box.height * anchor.y - anchor.clientY,
        behavior: 'instant',
      })
    }

    const zoomWithWheel = (event: WheelEvent) => {
      const { clientX, clientY, deltaMode, deltaX, deltaY } = event
      if (
        event.defaultPrevented ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        !deltaY ||
        Math.abs(deltaX) > Math.abs(deltaY)
      )
        return

      const bounds = canvas.current?.getBoundingClientRect()
      if (!bounds?.width || !bounds.height) return
      event.preventDefault()
      if (pan.current || drag.current) return

      const units = deltaMode === 1 ? 16 : deltaMode === 2 ? drawing.clientHeight : 1
      const delta = Math.max(-160, Math.min(160, deltaY * units))
      const previous = zoomAnchor.current?.zoom ?? zoom
      const scaled = Math.round(previous * Math.exp(-delta * 0.0015))
      const next = limitStageZoom(scaled === previous ? previous - Math.sign(delta) : scaled)
      if (next === previous) return

      zoomAnchor.current = {
        clientX,
        clientY,
        x: (clientX - bounds.left) / bounds.width,
        y: (clientY - bounds.top) / bounds.height,
        zoom: next,
      }
      onZoomChange(next)
    }

    drawing.addEventListener('wheel', zoomWithWheel, { passive: false })
    return () => drawing.removeEventListener('wheel', zoomWithWheel)
  }, [navigable, onZoomChange, viewport, zoom])

  function startPan(event: PointerEvent<HTMLDivElement>) {
    if (
      !navigable ||
      event.button !== 0 ||
      event.pointerType !== 'mouse' ||
      pan.current ||
      drag.current ||
      (event.target as Element).closest('button')
    )
      return

    const drawing = event.currentTarget
    const { left, top } = drawing.getBoundingClientRect()
    const { clientX, clientY, pointerId } = event
    if (
      clientX >= left + drawing.clientLeft + drawing.clientWidth ||
      clientY >= top + drawing.clientTop + drawing.clientHeight
    )
      return

    event.preventDefault()
    drawing.focus({ preventScroll: true })
    drawing.setPointerCapture(pointerId)
    pan.current = {
      pointer: pointerId,
      clientX,
      clientY,
      scrollLeft: drawing.scrollLeft,
      scrollTop: drawing.scrollTop,
    }
    setPanning(true)
  }

  function movePointer(event: PointerEvent<HTMLDivElement>) {
    const active = pan.current
    if (active?.pointer !== event.pointerId) {
      updateDrag(event)
      return
    }
    event.currentTarget.scrollTo({
      left: active.scrollLeft + active.clientX - event.clientX,
      top: active.scrollTop + active.clientY - event.clientY,
      behavior: 'instant',
    })
  }

  function endPan(event: PointerEvent<HTMLDivElement>) {
    if (pan.current?.pointer !== event.pointerId) return
    pan.current = null
    setPanning(false)
  }

  function coordinates(event: Point) {
    const box = canvas.current?.getBoundingClientRect()
    if (!box?.width || !box.height) return null
    return {
      x: ((event.clientX - box.left) * dimensions.width) / box.width,
      y: ((box.bottom - event.clientY) * dimensions.height) / box.height,
      yScale: dimensions.height / box.height,
    }
  }

  function destination(event: Point, current: Drag): Preview | undefined {
    if (document.elementFromPoint(event.clientX, event.clientY)?.closest('.planogram-inspector'))
      return
    if (current.kind !== 'module') {
      const area = viewport.current?.getBoundingClientRect()
      const gutter = current.kind === 'placement' ? 24 : 0
      if (
        !area ||
        event.clientX < area.left - gutter ||
        event.clientX > area.right + gutter ||
        event.clientY < area.top ||
        event.clientY > area.bottom
      )
        return
    }
    const point = coordinates(event)
    if (!point) return
    if (current.kind === 'module') {
      const index = ordered.findIndex((item) => point.x < item.x + item.width)
      return { kind: 'module', target: index < 0 ? ordered.length - 1 : index }
    }

    const bottom = point.y - current.grabY
    let nearest:
      | {
          target: NonNullable<ReturnType<typeof shelves.get>>
          horizontal: number
          vertical: number
        }
      | undefined
    for (const target of shelves.values()) {
      const { module, shelf } = target
      const start = module.x + shelf.x
      const horizontal = Math.max(0, start - point.x, point.x - (start + shelf.width))
      if (current.kind === 'catalog' && horizontal > 0) continue
      if (point.y < -10 * point.yScale || point.y > module.height + 10 * point.yScale) continue
      const edge = shelf.elevation + shelf.thickness
      const direct = Math.abs(point.y - edge)
      const vertical =
        direct < 6 * point.yScale ? direct - 6 * point.yScale : Math.abs(bottom - edge)
      if (
        !nearest ||
        horizontal < nearest.horizontal ||
        (horizontal === nearest.horizontal && vertical < nearest.vertical)
      )
        nearest = { target, horizontal, vertical }
    }
    if (!nearest) return

    const { module, shelf } = nearest.target
    const item = { ...current.item, shelfId: shelf.id }
    const neighbors = placements.filter(
      (placement) => placement.shelfId === shelf.id && !current.ids.includes(placement.id),
    )
    const x = point.x - module.x - shelf.x
    const index = neighbors.filter(
      (neighbor) => x > neighbor.x + placementRectangle(neighbor, nearest.target).width / 2,
    ).length
    if (current.kind === 'catalog') {
      const arranged = insertShelfPlacement(placements, item, index)
      return {
        kind: 'catalog',
        item: arranged.find((placement) => placement.id === item.id)!,
        placements: arranged,
        index,
        issue: layoutIssue(shelves, arranged) ?? undefined,
      }
    }
    if (
      current.kind === 'placement' &&
      current.ids.length === 1 &&
      current.item.shelfId === shelf.id
    ) {
      if (reorder && neighbors.length) {
        const arranged = reorderShelfPlacements(placements, item.id, index)
        return {
          kind: 'reorder',
          item: arranged.find((placement) => placement.id === item.id)!,
          placements: arranged,
          index,
          issue: layoutIssue(shelves, arranged) ?? undefined,
        }
      }
      return {
        kind: 'placement',
        item: {
          ...item,
          x: clampPlacementX(item, shelf, point.x - current.grabX - module.x - shelf.x),
        },
      }
    }
    const arranged = transferShelfPlacements(placements, current.ids, shelf.id, index)
    return {
      kind: 'transfer',
      item: arranged.find((placement) => placement.id === item.id)!,
      placements: arranged,
      index,
      ids: current.ids,
      issue: layoutIssue(shelves, arranged) ?? undefined,
    }
  }

  function startCatalog(event: PointerEvent<HTMLLIElement>, product: Product) {
    if (
      !dropProduct ||
      !editable ||
      !shelves.size ||
      event.button !== 0 ||
      drag.current ||
      pan.current
    )
      return
    const item = catalogPlacement(product, '')
    if (!item) return
    event.preventDefault()
    viewport.current?.focus({ preventScroll: true })
    drag.current = {
      kind: 'catalog',
      item,
      grabX: 0,
      grabY: 0,
      ids: [item.id],
      pointer: event.pointerId,
      clientX: event.clientX,
      clientY: event.clientY,
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function start(
    event: PointerEvent<HTMLButtonElement>,
    item: { kind: 'module'; id: string } | { kind: 'placement'; item: Placement },
  ) {
    if (event.button !== 0 || drag.current || pan.current) return
    pointerMoved.current = false
    const origin = { pointer: event.pointerId, clientX: event.clientX, clientY: event.clientY }
    if (item.kind === 'module') {
      if (!structure) return
      structure.select(item)
      drag.current = { ...item, ...origin }
    } else {
      event.preventDefault()
      selectingByPointer.current = true
      event.currentTarget.focus({ preventScroll: true })
      selectingByPointer.current = false
      if (event.ctrlKey || event.metaKey || event.shiftKey) return
      const ids = selectedIds.includes(item.item.id) ? [...selectedIds] : [item.item.id]
      select(item.item.id, 'preserve')
      if (!editable) return
      const target = shelves.get(item.item.shelfId)
      const point = coordinates(event)
      if (!target || !point) return
      const rect = placementRectangle(item.item, target)
      drag.current = {
        ...item,
        ...origin,
        grabX: point.x - rect.left,
        grabY: point.y - rect.bottom,
        ids: orderPlacementsVisually(
          placements.filter((placement) => ids.includes(placement.id)),
          shelves,
        ).map((placement) => placement.id),
      }
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function moved(event: PointerEvent, current: Drag) {
    return Math.hypot(event.clientX - current.clientX, event.clientY - current.clientY) >= 4
  }

  function updateDrag(event: PointerEvent) {
    const current = drag.current
    if (!current || current.pointer !== event.pointerId || !moved(event, current)) return
    pointerMoved.current = true
    cursor.current = { clientX: event.clientX, clientY: event.clientY }
    if (!scrollFrame.current) scrollFrame.current = requestAnimationFrame(scrollToDrawing)
    setPreview(destination(event, current))
  }

  function scrollToDrawing() {
    scrollFrame.current = 0
    const current = drag.current
    const point = cursor.current
    const drawing = viewport.current
    if (!current || !point || !drawing) return
    const area = drawing.getBoundingClientRect()
    const { clientX: x, clientY: y } = point
    const editor = drawing.closest('.planogram-editor')
    const scroller = editor ?? document.scrollingElement
    const top = drawing.scrollTop
    const left = drawing.scrollLeft
    const pageTop = scroller?.scrollTop
    if (x >= area.left - 10 && x <= area.right + 10 && y >= area.top && y <= area.bottom) {
      if (x > area.right - 24) drawing.scrollLeft += 12
      if (x < area.left + 24) drawing.scrollLeft -= 12
      if (y > area.bottom - 24) drawing.scrollTop += 12
      if (y < area.top + 24) drawing.scrollTop -= 12
    }
    if (scroller && current.kind === 'catalog' && top === drawing.scrollTop) {
      const edge = editor?.getBoundingClientRect() ?? { top: 0, bottom: window.innerHeight }
      if (y < edge.top + 52) scroller.scrollTop -= 14
      if (y > edge.bottom - 52) scroller.scrollTop += 14
    }
    if (top !== drawing.scrollTop || left !== drawing.scrollLeft || pageTop !== scroller?.scrollTop)
      setPreview(destination(point, current))
    scrollFrame.current = requestAnimationFrame(scrollToDrawing)
  }

  function clearDrag() {
    drag.current = null
    cursor.current = null
    cancelAnimationFrame(scrollFrame.current)
    scrollFrame.current = 0
    setPreview(undefined)
  }

  function endDrag(event: PointerEvent) {
    const current = drag.current
    if (!current || current.pointer !== event.pointerId) return
    clearDrag()
    if (!moved(event, current)) return
    const next = destination(event, current)
    if (current.kind === 'module') {
      if (next?.kind === 'module') structure?.moveModule(current.id, next.target)
    } else if (!next || next.kind === 'module') report?.('Solte o produto sobre uma prateleira.')
    else if (next.issue) report?.(next.issue)
    else if (next.kind === 'catalog') dropProduct?.(next.item, next.index)
    else if (next.kind === 'reorder') reorder?.(next.item.id, next.index)
    else if (next.kind === 'transfer')
      transfer?.(next.ids ?? [next.item.id], next.item.shelfId, next.index)
    else move?.(next.item.id, next.item.x, next.item.shelfId)
  }

  function cancelDrag(event: PointerEvent) {
    if (drag.current?.pointer !== event.pointerId) return
    clearDrag()
  }

  useImperativeHandle(catalogDrag, () => ({
    start: startCatalog,
    move: updateDrag,
    end: endDrag,
    cancel: cancelDrag,
  }))

  function placementStyle(
    placement: Placement,
    shelf: NonNullable<ReturnType<typeof shelves.get>>,
  ) {
    const rect = placementRectangle(placement, shelf)
    return {
      left: percent(rect.left, dimensions.width),
      bottom: percent(rect.bottom, dimensions.height),
      width: percent(rect.width, dimensions.width),
      height: percent(rect.height, dimensions.height),
      backgroundSize: `${100 / placement.facings}% 100%`,
    }
  }

  const catalogItem = preview?.kind === 'catalog' ? preview.item : undefined
  const catalogShelf = catalogItem && shelves.get(catalogItem.shelfId)
  const invalidDrop = preview?.kind !== 'module' && Boolean(preview?.issue)
  const arrangedPlacements =
    preview && 'placements' in preview
      ? new Map(preview.placements.map((item) => [item.id, item]))
      : undefined

  function handleArrow(
    event: KeyboardEvent<HTMLButtonElement>,
    axis: 'horizontal' | 'vertical',
    change: (direction: -1 | 1) => void,
  ) {
    const negative = axis === 'horizontal' ? 'ArrowLeft' : 'ArrowDown'
    const positive = axis === 'horizontal' ? 'ArrowRight' : 'ArrowUp'
    if (
      event.altKey ||
      event.ctrlKey ||
      event.metaKey ||
      (event.key !== negative && event.key !== positive)
    )
      return
    event.preventDefault()
    change(event.key === negative ? -1 : 1)
  }

  return (
    <section className="panel planogram-stage" aria-labelledby="planogram-stage-heading">
      <div className="panel-heading planogram-stage__heading">
        <div>
          <h2 id="planogram-stage-heading">Vista frontal</h2>
          <p>
            {[equipment.name, [equipment.aisle, equipment.position].filter(Boolean).join(', ')]
              .filter(Boolean)
              .join(' · ')}
          </p>
          {cut ? (
            <p role="status">
              Recorte pendente: {cut.ids.length} {cut.ids.length === 1 ? 'exposição' : 'exposições'}
            </p>
          ) : (
            selectedIds.length > 1 && (
              <p role="status">{selectedIds.length} produtos selecionados</p>
            )
          )}
        </div>
        {cut ? (
          <Button onClick={cut.cancel}>Cancelar recorte</Button>
        ) : (
          selectedIds.length > 1 && <Button onClick={() => select('')}>Limpar seleção</Button>
        )}
        {structure && (
          <Button onClick={structure.addModule}>
            <Plus size={16} /> Adicionar gôndola
          </Button>
        )}
      </div>
      <div
        ref={viewport}
        className="planogram-viewport"
        tabIndex={0}
        aria-label="Área gráfica do planograma"
        data-navigable={navigable}
        data-panning={panning}
        onKeyDown={(event) => {
          const command = event.ctrlKey || event.metaKey
          if (
            drag.current &&
            ((!command && event.key === 'Delete') ||
              (command && ['x', 'v'].includes(event.key.toLowerCase())) ||
              (!command &&
                !event.altKey &&
                !event.shiftKey &&
                (/^[1-9]$/.test(event.key) ||
                  event.key === 'ArrowLeft' ||
                  event.key === 'ArrowRight') &&
                selectedIds.length > 0))
          ) {
            clearDrag()
          } else if (event.key === 'Escape' && drag.current) {
            event.preventDefault()
            event.stopPropagation()
            clearDrag()
          } else if (event.key === 'Escape' && cut) {
            event.preventDefault()
            event.stopPropagation()
            cut.cancel()
          } else if (event.key === 'Escape' && selectedIds.length > 1) {
            event.preventDefault()
            event.stopPropagation()
            select('')
          }
        }}
        onPointerDown={startPan}
        onPointerMove={movePointer}
        onPointerUp={(event) => {
          endPan(event)
          endDrag(event)
        }}
        onPointerCancel={(event) => {
          endPan(event)
          cancelDrag(event)
        }}
        onLostPointerCapture={(event) => {
          endPan(event)
          cancelDrag(event)
        }}
      >
        {modules.length ? (
          <div
            ref={canvas}
            className="fixture-drawing__canvas planogram-canvas"
            data-reordering={Boolean(arrangedPlacements)}
            style={{
              aspectRatio: dimensions.width / dimensions.height,
              width: dimensions.width * scale,
            }}
          >
            {ordered.map((module, index) => (
              <div
                className="fixture-drawing__module"
                key={module.id}
                data-selected={
                  structure?.selection?.kind === 'module' && structure.selection.id === module.id
                }
                data-drop={preview?.kind === 'module' && preview.target === index}
                style={{
                  left: percent(module.x, dimensions.width),
                  width: percent(module.width, dimensions.width),
                  height: percent(module.height, dimensions.height),
                }}
              >
                {structure ? (
                  <button
                    type="button"
                    className="planogram-module-handle"
                    data-module-id={module.id}
                    title={`Arrastar ${module.name}`}
                    aria-label={`Gôndola ${module.name}`}
                    aria-pressed={
                      structure.selection?.kind === 'module' && structure.selection.id === module.id
                    }
                    onClick={() => structure.select({ kind: 'module', id: module.id })}
                    onFocus={() => structure.select({ kind: 'module', id: module.id })}
                    onPointerDown={(event) => start(event, { kind: 'module', id: module.id })}
                    onKeyDown={(event) =>
                      handleArrow(event, 'horizontal', (direction) =>
                        structure.moveModule(module.id, index + direction),
                      )
                    }
                  >
                    <GripVertical aria-hidden="true" size={14} /> <span>{module.name}</span>
                  </button>
                ) : (
                  <span className="planogram-module-label">{module.name}</span>
                )}
                {module.shelves.map((shelf) => {
                  const active = structure?.selection?.id === shelf.id
                  const target = preview?.kind !== 'module' && preview?.item.shelfId === shelf.id
                  const bounds = {
                    left: percent(shelf.x, module.width),
                    width: percent(shelf.width, module.width),
                    bottom: percent(shelf.elevation, module.height),
                    height: percent(shelf.thickness, module.height),
                  }
                  return (
                    <div
                      key={shelf.id}
                      className="fixture-drawing__shelf"
                      title={shelf.name}
                      data-selected={active || target}
                      data-drop-invalid={target && Boolean(invalidDrop)}
                      style={bounds}
                    >
                      {structure && (
                        <button
                          type="button"
                          className="planogram-shelf-handle"
                          aria-label={`${module.name}, ${shelf.name}`}
                          aria-pressed={active}
                          onClick={() => structure.select({ kind: 'shelf', id: shelf.id })}
                          onFocus={() => structure.select({ kind: 'shelf', id: shelf.id })}
                          onKeyDown={(event) =>
                            handleArrow(event, 'vertical', (direction) =>
                              structure.moveShelf(shelf.id, direction * (event.shiftKey ? 10 : 1)),
                            )
                          }
                        />
                      )}
                    </div>
                  )
                })}
              </div>
            ))}
            {placements.map((placement) => {
              const shelf = shelves.get(placement.shelfId)
              if (!shelf) return null
              const origin =
                arrangedPlacements?.get(placement.id) ??
                (preview?.kind === 'placement' && preview.item.id === placement.id
                  ? preview.item
                  : placement)
              return (
                <button
                  key={placement.id}
                  data-placement-id={placement.id}
                  type="button"
                  className="planogram-placement"
                  title={`${placement.product.name} · ${placement.facings} frentes`}
                  aria-label={`${placement.product.name}, ${shelf.module.name}, ${shelf.shelf.name}, posição ${placement.x} mm`}
                  aria-pressed={selectedIds.includes(placement.id)}
                  data-editable={editable}
                  data-cut={cut?.ids.includes(placement.id) ?? false}
                  data-dragging={
                    (preview?.kind === 'reorder' || preview?.kind === 'transfer') &&
                    (preview.ids ?? [preview.item.id]).includes(placement.id)
                  }
                  data-invalid={origin !== placement && invalidDrop}
                  style={placementStyle(origin, shelves.get(origin.shelfId) ?? shelf)}
                  onClick={(event) => {
                    if (event.shiftKey)
                      select(placement.id, event.ctrlKey || event.metaKey ? 'range-add' : 'range')
                    else if (event.ctrlKey || event.metaKey) select(placement.id, 'toggle')
                    else if (event.detail === 0 || !pointerMoved.current) select(placement.id)
                    pointerMoved.current = false
                  }}
                  onFocus={() => {
                    if (!selectingByPointer.current) select(placement.id, 'preserve')
                  }}
                  onPointerDown={(event) => start(event, { kind: 'placement', item: placement })}
                  onKeyDown={(event) => {
                    if (!editable || !event.shiftKey) return
                    handleArrow(event, 'horizontal', (direction) => {
                      select(placement.id)
                      move?.(
                        placement.id,
                        round(Math.max(0, placement.x + direction * 10)),
                        placement.shelfId,
                      )
                    })
                  }}
                >
                  <ProductPhoto
                    productId={placement.productId}
                    sku={placement.product.sku}
                    facings={placement.facings}
                    stacks={placement.stacks}
                  />
                </button>
              )
            })}
            {catalogItem && catalogShelf && (
              <div
                aria-hidden="true"
                className="planogram-placement planogram-placement--preview"
                data-invalid={Boolean(invalidDrop)}
                style={placementStyle(catalogItem, catalogShelf)}
              >
                <ProductPhoto
                  productId={catalogItem.productId}
                  sku={catalogItem.product.sku}
                  facings={catalogItem.facings}
                  stacks={catalogItem.stacks}
                />
              </div>
            )}
          </div>
        ) : (
          <p className="form-hint">
            {structure ? 'Adicione uma gôndola para começar.' : 'Estrutura vazia.'}
          </p>
        )}
      </div>
      <p className="form-hint planogram-stage__note">
        {navigable && 'Use a rodinha para ampliar ou reduzir e arraste o fundo para navegar. '}
        {editable && 'Arraste produtos para reordenar ou mudar de prateleira. '}
        {structure && 'Arraste a alça da gôndola para reordenar. '}
        {editable &&
          'Use 1 a 9 para definir as frentes, → para aumentar e ← para diminuir. Ctrl+clique alterna produtos e Shift+clique seleciona um intervalo. '}
        {editable && 'Use Ctrl+C, Ctrl+X, Ctrl+V e Delete na seleção.'}
        {!editable && `${dimensions.width} × ${dimensions.height} mm`}
      </p>
      {issue && (
        <p className="alert planogram-stage__note" role="alert">
          {issue}
        </p>
      )}
    </section>
  )
}
