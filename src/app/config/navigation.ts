import { ClipboardCheck, Database, Images, LayoutGrid, Store, UsersRound } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { approvalPermissions } from '../../contracts/approvals'
import type { Permission } from '../../contracts/workspace'

interface NavigationItem {
  label: string
  icon: LucideIcon
  to: string
  permissions?: readonly Permission[]
}

export const navigation: { label: string; items: NavigationItem[] }[] = [
  {
    label: 'Planogramação',
    items: [
      {
        label: 'Planogramas',
        icon: LayoutGrid,
        to: '/planogramas',
        permissions: ['PLANOGRAM_VIEW'],
      },
      {
        label: 'Aprovações',
        icon: ClipboardCheck,
        to: '/aprovacoes',
        permissions: approvalPermissions,
      },
    ],
  },
  {
    label: 'Cadastros',
    items: [
      { label: 'Lojas', icon: Store, to: '/lojas', permissions: ['STORE_VIEW'] },
      {
        label: 'Importação de produtos',
        icon: Database,
        to: '/importacoes',
        permissions: ['IMPORT_VIEW'],
      },
      { label: 'Imagens', icon: Images, to: '/imagens', permissions: ['IMAGE_VIEW'] },
    ],
  },
  {
    label: 'Conta',
    items: [{ label: 'Perfis e permissões', icon: UsersRound, to: '/permissoes' }],
  },
]

export const roleLabels = {
  'platform-admin': 'Superadministrador',
  'company-admin': 'Administrador da empresa',
  manager: 'Gestora de planogramação',
  planner: 'Planogramador',
  analyst: 'Analista comercial',
  approver: 'Aprovador',
  'store-manager': 'Gestor de loja',
  operator: 'Operador de loja',
  auditor: 'Auditor',
} as const
