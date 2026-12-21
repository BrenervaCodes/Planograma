import { z } from 'zod'
import { draftModuleListSchema } from './fixture-geometry-validation'
import { maxPlacementCount, maxPlacements, projectPriorities, projectStatuses } from './planning'

const key = z.string().min(1).max(150)
const date = z.union([z.literal(''), z.iso.date()])
const name = z.string().trim().min(1).max(120)

export const projectFieldsSchema = z.object({
  name: z.string().trim().min(1).max(120),
  description: z.string().trim().max(1000),
  objective: z.string().trim().max(500),
  category: z.string().trim().min(1).max(120),
  storeIds: z.array(key).min(1),
  clusterIds: z.array(key),
  owners: z.array(z.string().min(1).max(120)).min(1),
  priority: z.enum(Object.keys(projectPriorities) as (keyof typeof projectPriorities)[]),
  status: z.enum(Object.keys(projectStatuses) as (keyof typeof projectStatuses)[]),
  startDate: date,
  dueDate: date,
})

const draftTarget = z.object({
  name,
  projectId: key.optional(),
  storeId: key,
})

export const draftCreateSchema = z.union([
  draftTarget.extend({
    category: z.string().trim().min(1).max(120),
    origin: z.discriminatedUnion('kind', [
      z.object({ kind: z.literal('blank') }),
      z.object({
        kind: z.literal('copy'),
        storeId: key,
        planogramId: key,
        revision: z.number().int().positive(),
      }),
    ]),
    assignmentId: z.never().optional(),
  }),
  draftTarget.extend({
    assignmentId: key,
    category: z.never().optional(),
    origin: z.never().optional(),
  }),
])

export const draftRevisionSchema = z.object({ revision: z.number().int().positive() })
export const draftDuplicateSchema = draftRevisionSchema.extend({ name })

const count = z.number().int().min(1).max(maxPlacementCount)
export const draftWriteSchema = draftRevisionSchema.extend({
  geometry: z
    .object({
      dimensions: z.object({ width: z.number(), height: z.number(), depth: z.number() }),
      modules: draftModuleListSchema,
    })
    .optional(),
  placements: z
    .array(
      z.object({
        id: key,
        productId: key,
        shelfId: key,
        copiedFrom: key.optional(),
        x: z.number().min(0).max(30000),
        rotation: z.union([z.literal(0), z.literal(90)]),
        facings: count,
        rows: count,
        stacks: count,
      }),
    )
    .max(maxPlacements),
})
