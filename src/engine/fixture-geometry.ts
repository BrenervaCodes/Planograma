import type { FixtureModule, FixtureShelf } from '../contracts/fixture-geometry'
import type { Dimensions, Fixture } from '../contracts/operations'

export const maxModules = 30
export const maxShelves = 200
const ticks = (mm: number) => Math.round(mm * 100)
const limitTicks = (mm: number) => Math.floor(mm * 100 + 1e-7)
const mm = (value: number) => value / 100
const maxLayoutWidth = Number.MAX_SAFE_INTEGER / 100
const measurement = (value: number, min: number, max = 30000) =>
  Number.isFinite(value) &&
  value >= min &&
  value <= max &&
  Math.abs(value - mm(ticks(value))) < 1e-9

function intersects(start: number, size: number, other: number, otherSize: number) {
  return ticks(start) < ticks(other) + ticks(otherSize) && ticks(other) < ticks(start) + ticks(size)
}

export function shelfCount(modules: FixtureModule[]) {
  return modules.reduce((count, module) => count + module.shelves.length, 0)
}

export function geometryError(
  dimensions: Dimensions,
  modules: FixtureModule[],
  draft = false,
): string | null {
  if (!draft && (modules.length < 1 || modules.length > maxModules))
    return `O equipamento deve ter entre 1 e ${maxModules} módulos.`
  if (!draft && shelfCount(modules) > maxShelves)
    return `O equipamento aceita até ${maxShelves} prateleiras.`

  const ids = new Set<string>()
  let previousEnd = 0
  for (const module of [...modules].sort((a, b) => a.x - b.x)) {
    if (!module.id || ids.has(module.id)) return 'Os identificadores da geometria devem ser únicos.'
    ids.add(module.id)
    if (!module.name.trim() || module.name.trim().length > 80) return 'Revise o nome do módulo.'
    if (
      !measurement(module.x, 0, draft ? maxLayoutWidth : 30000) ||
      ![module.width, module.height, module.depth].every((value) => measurement(value, 0.01))
    )
      return `Revise as medidas de ${module.name}. Use até duas casas decimais.`
    if (
      ticks(module.x) + ticks(module.width) > limitTicks(dimensions.width) ||
      ticks(module.height) > limitTicks(dimensions.height) ||
      ticks(module.depth) > limitTicks(dimensions.depth)
    )
      return `${module.name} ultrapassa as dimensões do equipamento.`
    if (ticks(module.x) < previousEnd) return `${module.name} se sobrepõe a outro módulo.`
    previousEnd = ticks(module.x) + ticks(module.width)

    for (const [shelfIndex, shelf] of module.shelves.entries()) {
      if (!shelf.id || ids.has(shelf.id)) return 'Os identificadores da geometria devem ser únicos.'
      ids.add(shelf.id)
      if (!shelf.name.trim() || shelf.name.trim().length > 80) return 'Revise o nome da prateleira.'
      if (
        !measurement(shelf.x, 0) ||
        !measurement(shelf.elevation, 0) ||
        ![shelf.width, shelf.depth, shelf.thickness].every((value) => measurement(value, 0.01)) ||
        (shelf.capacityKg !== null && !measurement(shelf.capacityKg, 0.01))
      )
        return `Revise as medidas ou a capacidade de ${shelf.name} em ${module.name}.`
      if (
        ticks(shelf.x) + ticks(shelf.width) > ticks(module.width) ||
        ticks(shelf.elevation) + ticks(shelf.thickness) > ticks(module.height) ||
        ticks(shelf.depth) > ticks(module.depth)
      )
        return `${shelf.name} ultrapassa os limites de ${module.name}.`
      if (
        module.shelves
          .slice(0, shelfIndex)
          .some(
            (other) =>
              intersects(shelf.x, shelf.width, other.x, other.width) &&
              intersects(shelf.elevation, shelf.thickness, other.elevation, other.thickness),
          )
      )
        return `${shelf.name} se sobrepõe a outra prateleira em ${module.name}.`
    }
  }
  return null
}

export function draftGeometryError(dimensions: Dimensions, modules: FixtureModule[]) {
  if (
    !measurement(dimensions.width, 0.01, maxLayoutWidth) ||
    !measurement(dimensions.height, 0.01) ||
    !measurement(dimensions.depth, 0.01)
  )
    return 'Revise as dimensões do planograma. Use até duas casas decimais.'
  return geometryError(dimensions, modules, true)
}

export const defaultDraftDimensions: Dimensions = { width: 1300, height: 1800, depth: 450 }

export function draftBounds(modules: FixtureModule[]): Dimensions {
  if (!modules.length) return defaultDraftDimensions
  return modules.reduce(
    (bounds, module) => ({
      width: Math.max(bounds.width, mm(ticks(module.x) + ticks(module.width))),
      height: Math.max(bounds.height, module.height),
      depth: Math.max(bounds.depth, module.depth),
    }),
    { width: 0, height: 0, depth: 0 },
  )
}

export function reorderModules(ordered: FixtureModule[], id: string, target: number) {
  const origin = ordered.findIndex((module) => module.id === id)
  if (origin < 0 || origin === target || target < 0 || target >= ordered.length) return ordered
  const next = [...ordered]
  const [module] = next.splice(origin, 1)
  next.splice(target, 0, module)
  let end = 0
  return next.map((item, index) => {
    const previous = ordered[index - 1]
    const gap = ticks(ordered[index].x) - (previous ? ticks(previous.x) + ticks(previous.width) : 0)
    const x = end + Math.max(0, gap)
    end = x + ticks(item.width)
    return { ...item, x: mm(x) }
  })
}

export function removeModuleAndCloseGap(ordered: FixtureModule[], id: string) {
  const index = ordered.findIndex((module) => module.id === id)
  if (index < 0) return ordered
  const before = ordered.slice(0, index)
  const after = ordered.slice(index + 1)
  if (!after.length) return before

  const previous = before.at(-1)
  const left = previous ? ticks(previous.x) + ticks(previous.width) : ticks(ordered[index].x)
  const shift = ticks(after[0].x) - left
  return [...before, ...after.map((module) => ({ ...module, x: mm(ticks(module.x) - shift) }))]
}

export function defaultModules(
  fixture: Pick<Fixture, 'dimensions' | 'id' | 'shelfCount'>,
): FixtureModule[] {
  const { width, height, depth } = fixture.dimensions
  const heightTicks = limitTicks(height)
  const widthTicks = limitTicks(width)
  const depthTicks = limitTicks(depth)
  const count = Math.min(fixture.shelfCount, heightTicks)
  const interval = heightTicks / (count + 1)
  const thickness = mm(Math.max(1, Math.min(2500, Math.floor(interval / 5))))
  return [
    {
      id: `${fixture.id}-module-1`,
      name: 'Módulo 1',
      x: 0,
      width: mm(widthTicks),
      height: mm(heightTicks),
      depth: mm(depthTicks),
      shelves: Array.from({ length: count }, (_, index) => ({
        id: `${fixture.id}-shelf-${index + 1}`,
        name: `Prateleira ${index + 1}`,
        x: 0,
        elevation: mm(Math.floor((index + 1) * interval)),
        width: mm(widthTicks),
        depth: mm(depthTicks),
        thickness,
        capacityKg: null,
      })),
    },
  ]
}

function largestGap(limit: number, occupied: { start: number; size: number }[]) {
  let end = 0
  let best = { start: 0, size: 0 }
  for (const item of occupied.sort((a, b) => a.start - b.start)) {
    const start = ticks(item.start)
    if (start - end > best.size) best = { start: end, size: start - end }
    end = Math.max(end, start + ticks(item.size))
  }
  const max = limitTicks(limit)
  if (max - end > best.size) best = { start: end, size: max - end }
  return { start: mm(best.start), size: mm(best.size) }
}

export function moduleGap(dimensions: Dimensions, modules: FixtureModule[]) {
  return largestGap(
    dimensions.width,
    modules.map(({ x, width }) => ({ start: x, size: width })),
  )
}

export function newShelf(module: FixtureModule, id: string): FixtureShelf | null {
  const gap = largestGap(
    module.height,
    module.shelves.map(({ elevation, thickness }) => ({ start: elevation, size: thickness })),
  )
  if (gap.size < 0.01) return null
  const thickness = Math.min(25, gap.size)
  return {
    id,
    name: `Prateleira ${module.shelves.length + 1}`,
    x: 0,
    elevation: mm(ticks(gap.start) + Math.floor((ticks(gap.size) - ticks(thickness)) / 2)),
    width: module.width,
    depth: module.depth,
    thickness,
    capacityKg: null,
  }
}
