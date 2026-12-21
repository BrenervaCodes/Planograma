import type { Dimensions } from './operations'

export interface FixtureShelf {
  id: string
  name: string
  x: number
  elevation: number
  width: number
  depth: number
  thickness: number
  capacityKg: number | null
}

export interface FixtureModule extends Dimensions {
  id: string
  name: string
  x: number
  shelves: FixtureShelf[]
}

export interface FixtureGeometryWrite {
  revision: string
  modules: FixtureModule[]
}

export interface FixtureGeometry extends FixtureGeometryWrite {
  dimensions: Dimensions
  configured: boolean
}
