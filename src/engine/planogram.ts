import type { FixtureModule, FixtureShelf } from '../contracts/fixture-geometry'
import type { Product } from '../contracts/operations'
import type { Placement } from '../contracts/planning'
import { maxPlacementCount, maxPlacements } from '../contracts/planning'

const mm = (ticks: number) => ticks / 100
const ticks = (value: number) => Math.round(value * 100)
const overlaps = (left: number, right: number, otherLeft: number, otherRight: number) =>
  left < otherRight && otherLeft < right

export function shelfIndex(modules: FixtureModule[]) {
  return new Map(
    modules.flatMap((module) =>
      module.shelves.map((shelf) => [shelf.id, { module, shelf }] as const),
    ),
  )
}

export function orderPlacementsVisually<Item extends Placement>(
  placements: Item[],
  shelves: ReturnType<typeof shelfIndex>,
) {
  return [...placements].sort((a, b) => {
    const first = shelves.get(a.shelfId)
    const second = shelves.get(b.shelfId)
    if (!first || !second) return 0
    return (
      first.module.x - second.module.x ||
      second.shelf.elevation - first.shelf.elevation ||
      first.shelf.x + a.x - second.shelf.x - b.x
    )
  })
}

export function catalogPlacement(product: Product, shelfId: string): Placement | null {
  if (!product.dimensions) return null
  return {
    id: crypto.randomUUID(),
    productId: product.id,
    shelfId,
    x: 0,
    rotation: 0,
    facings: 1,
    rows: 1,
    stacks: 1,
    product: { sku: product.sku, name: product.name, dimensions: product.dimensions },
  }
}

function block(placement: Placement) {
  const { width, height, depth } = placement.product.dimensions
  return {
    width: ticks(placement.rotation === 90 ? depth : width) * placement.facings,
    height: ticks(height) * placement.stacks,
    depth: ticks(placement.rotation === 90 ? width : depth) * placement.rows,
  }
}

export function clampPlacementX(placement: Placement, shelf: FixtureShelf, x = placement.x) {
  const right = Math.max(0, ticks(shelf.width) - block(placement).width)
  return mm(Math.max(0, Math.min(right, ticks(x))))
}

export const noShelfSpace = (name: string) =>
  `${name} não cabe no espaço livre da prateleira selecionada.`

export function closePlacementGaps<Item extends Placement>(previous: Placement[], next: Item[]) {
  const remaining = new Map(next.map((item) => [item.id, item]))
  const vacated = new Map<string, number>()
  for (const item of previous) {
    if (remaining.get(item.id)?.shelfId === item.shelfId) continue
    const start = Math.min(vacated.get(item.shelfId) ?? Infinity, ticks(item.x))
    vacated.set(item.shelfId, start)
  }

  const positions = new Map<string, number>()
  for (const [shelfId, start] of vacated) {
    const ordered = next.filter((item) => item.shelfId === shelfId).sort((a, b) => a.x - b.x)
    let edge = 0
    for (const item of ordered) {
      const x = ticks(item.x) < start ? ticks(item.x) : edge
      positions.set(item.id, mm(x))
      edge = x + block(item).width
    }
  }
  return next.map((item) => {
    const x = positions.get(item.id)
    return x !== undefined && x !== item.x ? { ...item, x } : item
  })
}

export function reorderShelfPlacements<Item extends Placement>(
  placements: Item[],
  id: string,
  index: number,
) {
  const item = placements.find((placement) => placement.id === id)
  if (!item || !Number.isInteger(index)) return placements
  const ordered = placements
    .filter((placement) => placement.shelfId === item.shelfId)
    .sort((a, b) => a.x - b.x)
  const origin = ordered.indexOf(item)
  const destination = Math.max(0, Math.min(index, ordered.length - 1))
  if (origin === destination) return placements

  ordered.splice(origin, 1)
  ordered.splice(destination, 0, item)
  return arrangeShelfPlacements(placements, ordered)
}

export function setPlacementFacings<Item extends Placement>(
  placements: Item[],
  id: string,
  facings: number,
) {
  return setPlacementsFacings(placements, [id], facings)
}

export function setPlacementsFacings<Item extends Placement>(
  placements: Item[],
  ids: readonly string[],
  facings: number,
) {
  return changePlacementsFacings(placements, ids, () => facings)
}

export function adjustPlacementsFacings<Item extends Placement>(
  placements: Item[],
  ids: readonly string[],
  direction: -1 | 1,
) {
  if (direction !== -1 && direction !== 1) return placements
  return changePlacementsFacings(placements, ids, (item) =>
    Math.max(1, Math.min(maxPlacementCount, item.facings + direction)),
  )
}

function changePlacementsFacings<Item extends Placement>(
  placements: Item[],
  ids: readonly string[],
  value: (item: Item) => number,
) {
  const selected = new Set(ids)
  const targets = placements.filter((item) => selected.has(item.id))
  if (!selected.size || selected.size !== ids.length || targets.length !== ids.length)
    return placements
  const updates = new Map<string, Item>()
  for (const item of targets) {
    const facings = value(item)
    if (!Number.isInteger(facings) || facings < 1 || facings > maxPlacementCount) return placements
    if (item.facings !== facings) updates.set(item.id, { ...item, facings })
  }
  if (!updates.size) return placements
  const affectedShelves = new Set([...updates.values()].map((item) => item.shelfId))
  for (const shelfId of affectedShelves) {
    const ordered = placements.filter((item) => item.shelfId === shelfId).sort((a, b) => a.x - b.x)
    let edge: number | undefined
    for (const original of ordered) {
      const updated = updates.get(original.id)
      if (edge === undefined) {
        if (!updated) continue
        edge = ticks(original.x)
      }
      const item = updated ?? original
      const x = mm(edge)
      if (item.x !== x) updates.set(item.id, { ...item, x })
      edge += block(item).width
    }
  }
  return placements.map((item) => updates.get(item.id) ?? item)
}

export function insertShelfPlacement<Item extends Placement>(
  placements: Item[],
  candidate: Item,
  index: number,
) {
  return insertShelfPlacements(placements, [candidate], index)
}

export function insertShelfPlacements<Item extends Placement>(
  placements: Item[],
  candidates: Item[],
  index: number,
) {
  const first = candidates[0]
  if (
    !first ||
    !Number.isInteger(index) ||
    candidates.some((item) => item.shelfId !== first.shelfId)
  )
    return placements
  const ordered = placements
    .filter((item) => item.shelfId === first.shelfId)
    .sort((a, b) => a.x - b.x)
  ordered.splice(Math.max(0, Math.min(index, ordered.length)), 0, ...candidates)
  return arrangeShelfPlacements([...placements, ...candidates], ordered)
}

export function transferShelfPlacement<Item extends Placement>(
  placements: Item[],
  id: string,
  shelfId: string,
  index: number,
) {
  const item = placements.find((placement) => placement.id === id)
  if (!item || item.shelfId === shelfId) return placements
  return transferShelfPlacements(placements, [id], shelfId, index)
}

export function transferShelfPlacements<Item extends Placement>(
  placements: Item[],
  ids: readonly string[],
  shelfId: string,
  index: number,
) {
  const ranks = new Map(ids.map((id, rank) => [id, rank]))
  const moving = placements
    .filter((item) => ranks.has(item.id))
    .sort((a, b) => ranks.get(a.id)! - ranks.get(b.id)!)
  if (!moving.length || moving.length !== ids.length || !Number.isInteger(index)) return placements
  const moved = new Map(moving.map((item) => [item.id, { ...item, shelfId }]))
  const ordered = placements
    .filter((placement) => placement.shelfId === shelfId && !ranks.has(placement.id))
    .sort((a, b) => a.x - b.x)
  ordered.splice(Math.max(0, Math.min(index, ordered.length)), 0, ...moved.values())
  const next = placements.map((placement) => moved.get(placement.id) ?? placement)
  return closePlacementGaps(placements, arrangeShelfPlacements(next, ordered))
}

function arrangeShelfPlacements<Item extends Placement>(placements: Item[], ordered: Item[]) {
  const positions = new Map<string, number>()
  let edge = 0
  for (const placement of ordered) {
    positions.set(placement.id, mm(edge))
    edge += block(placement).width
  }
  return placements.map((placement) => {
    const x = positions.get(placement.id)
    return x !== undefined && x !== placement.x ? { ...placement, x } : placement
  })
}

export function placementRectangle(
  placement: Placement,
  fixtureShelf: {
    module: FixtureModule
    shelf: FixtureShelf
  },
) {
  const { module, shelf } = fixtureShelf
  const size = block(placement)
  return {
    left: mm(ticks(module.x) + ticks(shelf.x) + ticks(placement.x)),
    bottom: mm(ticks(shelf.elevation) + ticks(shelf.thickness)),
    width: mm(size.width),
    height: mm(size.height),
    depth: mm(size.depth),
  }
}

export function layoutIssue(
  shelves: ReturnType<typeof shelfIndex>,
  placements: Placement[],
): string | null {
  if (placements.length > maxPlacements) return `O rascunho aceita até ${maxPlacements} exposições.`
  const ids = new Set<string>()
  const intervals = new Map<string, { left: number; right: number }[]>()
  for (const placement of placements) {
    const name = placement.product.name
    const target = shelves.get(placement.shelfId)
    if (!target) return `A prateleira de ${name} está indisponível.`
    if (ids.has(placement.id)) return 'Há identificadores de exposição duplicados.'
    ids.add(placement.id)
    const { module, shelf } = target
    const counts = [placement.facings, placement.rows, placement.stacks]
    if (counts.some((value) => !Number.isInteger(value) || value < 1 || value > maxPlacementCount))
      return `Use inteiros de 1 a ${maxPlacementCount} para frentes, fileiras e pilhas de ${name}.`
    if (
      !Number.isFinite(placement.x) ||
      placement.x < 0 ||
      Math.abs(placement.x - mm(ticks(placement.x))) > 1e-9
    )
      return `Informe uma posição horizontal válida para ${name}, com até duas casas decimais.`
    const size = block(placement)
    if (Object.values(size).some((value) => !Number.isFinite(value) || value < 1))
      return `Revise as dimensões de ${name} no catálogo.`

    const left = ticks(placement.x)
    const right = left + size.width
    if (right > ticks(shelf.width)) return `${name} ultrapassa a largura da prateleira.`
    if (size.depth > ticks(shelf.depth)) return `${name} ultrapassa a profundidade da prateleira.`
    const absoluteLeft = left + ticks(shelf.x)
    const absoluteRight = right + ticks(shelf.x)
    const shelfTop = ticks(shelf.elevation) + ticks(shelf.thickness)
    const ceiling = module.shelves.reduce((limit, other) => {
      const bottom = ticks(other.elevation)
      const start = ticks(other.x)
      return bottom >= shelfTop &&
        overlaps(absoluteLeft, absoluteRight, start, start + ticks(other.width))
        ? Math.min(limit, bottom)
        : limit
    }, ticks(module.height))
    if (shelfTop + size.height > ceiling) return `${name} ultrapassa a altura livre da prateleira.`
    const neighbors = intervals.get(shelf.id) ?? []
    if (neighbors.some((other) => overlaps(left, right, other.left, other.right)))
      return `${name} se sobrepõe a outra exposição.`
    neighbors.push({ left, right })
    intervals.set(shelf.id, neighbors)
  }
  return null
}

export function nextFreePlacement(
  shelves: ReturnType<typeof shelfIndex>,
  placements: Placement[],
  candidate: Placement,
) {
  const target = shelves.get(candidate.shelfId)
  if (!target) return null
  const origin = ticks(target.shelf.x)
  const spots = new Set([0])
  for (const item of placements)
    if (item.shelfId === candidate.shelfId) spots.add(ticks(item.x) + block(item).width)
  for (const shelf of target.module.shelves)
    if (shelf.id !== target.shelf.id)
      spots.add(Math.max(0, ticks(shelf.x) + ticks(shelf.width) - origin))
  for (const spot of [...spots].sort((a, b) => a - b)) {
    const next = { ...candidate, x: mm(spot) }
    if (!layoutIssue(shelves, [...placements, next])) return next
  }
  return null
}
