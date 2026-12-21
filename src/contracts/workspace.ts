export const permissions = [
  'DASHBOARD_VIEW',
  'PLANOGRAM_VIEW',
  'PLANOGRAM_CREATE',
  'PLANOGRAM_EDIT',
  'PLANOGRAM_DELETE',
  'PLANOGRAM_PUBLISH',
  'PLANOGRAM_APPROVE',
  'PLANOGRAM_EXPORT',
  'PUBLICATION_VIEW',
  'EXECUTION_VIEW',
  'AUDIT_VIEW',
  'PROJECT_VIEW',
  'PROJECT_MANAGE',
  'TEMPLATE_VIEW',
  'PRODUCT_VIEW',
  'PRODUCT_EDIT',
  'CATEGORY_VIEW',
  'CATEGORY_MANAGE',
  'IMPORT_VIEW',
  'IMPORT_CREATE',
  'IMPORT_EXECUTE',
  'QUERY_VIEW',
  'FIXTURE_VIEW',
  'IMAGE_VIEW',
  'IMAGE_MANAGE',
  'STORE_VIEW',
  'STORE_MANAGE',
  'CLUSTER_VIEW',
  'CLUSTER_MANAGE',
  'FIXTURE_MANAGE',
  'USER_MANAGE',
  'REPORT_VIEW',
  'REPORT_EXPORT',
  'PLATFORM_MANAGE',
] as const

export type Permission = (typeof permissions)[number]
export type Role =
  | 'platform-admin'
  | 'company-admin'
  | 'manager'
  | 'planner'
  | 'analyst'
  | 'approver'
  | 'store-manager'
  | 'operator'
  | 'auditor'

export interface User {
  id: string
  name: string
  email: string
}

export interface Membership {
  id: string
  name: string
  initials: string
  role: Role
  permissions: Permission[]
}

export interface Session {
  user: User
  companies: Membership[]
  activeCompanyId: string | null
}

export type AuthAction =
  'forgot-password' | 'reset-password' | 'verify-email' | 'mfa' | 'first-access' | 'accept-invite'
export interface AuthActionRequest {
  email?: string
  token?: string
  code?: string
  password?: string
}

export interface AuthActionResponse {
  message?: string
  session?: Session
}

export interface Store {
  id: string
  code: string
  name: string
  banner: string
  region: string
  city: string
  state: string
  format: string
  salesArea: number
  owner: string
  active: boolean
  notes: string
  clusterIds: string[]
}

export type StoreFields = Omit<Store, 'id' | 'clusterIds'>

export interface Workspace {
  stores: Store[]
  clusters: { id: string; name: string }[]
  categories: string[]
  activeCategories?: string[]
  owners: string[]
}

export type PlanogramStatus = 'draft' | 'review' | 'approved' | 'published' | 'executed'
export interface Planogram {
  id: string
  code: string
  name: string
  category: string
  owner: string
  version: number
  status: PlanogramStatus
  storeIds: string[]
  updatedAt: string
  projectId?: string
  hasDocument?: boolean
  latestApproval?: {
    id: string
    status: 'pending' | 'approved' | 'returned'
    comment: string
  }
}

export interface Publication {
  id: string
  planogramId: string
  planogram: string
  version: number
  owner: string
  storeIds: string[]
  publishedAt: string
  dueAt: string
  executionRate: number
  status: 'scheduled' | 'active' | 'closed'
}

export type ActivityKind = 'published' | 'approved' | 'imported' | 'executed' | 'review'

export interface Activity {
  id: string
  kind: ActivityKind
  title: string
  description: string
  createdAt: string
  target?: string
  read: boolean
}

export interface DashboardFilters {
  days: 7 | 30 | 90
  region?: string
  banner?: string
  cluster?: string
  category?: string
  owner?: string
}

export interface DashboardMetric {
  value: number
  delta: number | null
}

export interface DashboardPoint {
  label: string
  scheduled: number
  completed: number
}

export interface Dashboard {
  updatedAt: string
  metrics: {
    stores: DashboardMetric
    published: DashboardMetric
    pending: DashboardMetric
    compliance: DashboardMetric
  }
  trend: DashboardPoint[]
  distribution: Record<PlanogramStatus, number>
  recent: Planogram[]
  activity: Activity[]
  attention: Record<string, number>
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  pageSize: number
}
export interface ListFilters {
  page: number
  pageSize: number
  search?: string
  status?: string
}

export interface StoreFilters extends ListFilters {
  region?: string
  banner?: string
  clusterId?: string
}
