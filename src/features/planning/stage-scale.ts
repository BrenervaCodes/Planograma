import { defaultDraftDimensions } from '../../engine/fixture-geometry'

export const stagePixelsPerMillimeter = 430 / defaultDraftDimensions.height
const maximumStageZoom = 200
export const stageZoomSteps = [25, 50, 75, 100, 125, 150, maximumStageZoom]

export const limitStageZoom = (zoom: number) => Math.min(maximumStageZoom, Math.max(1, zoom))
