import { z } from 'zod'
import { maxModules, maxShelves } from '../engine/fixture-geometry'

const element = z.object({
  id: z.string().min(1).max(150),
  name: z.string().trim().min(1).max(80),
  x: z.number(),
  width: z.number(),
  depth: z.number(),
})
const shelf = element.extend({
  elevation: z.number(),
  thickness: z.number(),
  capacityKg: z.number().nullable(),
})
const module = element.extend({ height: z.number(), shelves: z.array(shelf) })
export const draftModuleListSchema = z.array(module)
export const moduleListSchema = z
  .array(module.extend({ shelves: z.array(shelf).max(maxShelves) }))
  .max(maxModules)
