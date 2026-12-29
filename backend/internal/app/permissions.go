package app

// Permissões do contrato (src/contracts/workspace.ts). O frontend usa a lista
// da sessão para menus e rotas; o servidor confere a mesma lista em toda rota.
const (
	PermDashboardView    = "DASHBOARD_VIEW"
	PermPlanogramView    = "PLANOGRAM_VIEW"
	PermPlanogramCreate  = "PLANOGRAM_CREATE"
	PermPlanogramEdit    = "PLANOGRAM_EDIT"
	PermPlanogramDelete  = "PLANOGRAM_DELETE"
	PermPlanogramPublish = "PLANOGRAM_PUBLISH"
	PermPlanogramApprove = "PLANOGRAM_APPROVE"
	PermPlanogramExport  = "PLANOGRAM_EXPORT"
	PermPublicationView  = "PUBLICATION_VIEW"
	PermExecutionView    = "EXECUTION_VIEW"
	PermAuditView        = "AUDIT_VIEW"
	PermProjectView      = "PROJECT_VIEW"
	PermProjectManage    = "PROJECT_MANAGE"
	PermTemplateView     = "TEMPLATE_VIEW"
	PermProductView      = "PRODUCT_VIEW"
	PermProductEdit      = "PRODUCT_EDIT"
	PermCategoryView     = "CATEGORY_VIEW"
	PermCategoryManage   = "CATEGORY_MANAGE"
	PermImportView       = "IMPORT_VIEW"
	PermImportCreate     = "IMPORT_CREATE"
	PermImportExecute    = "IMPORT_EXECUTE"
	PermQueryView        = "QUERY_VIEW"
	PermFixtureView      = "FIXTURE_VIEW"
	PermImageView        = "IMAGE_VIEW"
	PermImageManage      = "IMAGE_MANAGE"
	PermStoreView        = "STORE_VIEW"
	PermStoreManage      = "STORE_MANAGE"
	PermClusterView      = "CLUSTER_VIEW"
	PermClusterManage    = "CLUSTER_MANAGE"
	PermFixtureManage    = "FIXTURE_MANAGE"
	PermUserManage       = "USER_MANAGE"
	PermReportView       = "REPORT_VIEW"
	PermReportExport     = "REPORT_EXPORT"
	PermPlatformManage   = "PLATFORM_MANAGE"
)

// AllPermissions na ordem do contrato.
var AllPermissions = []string{
	PermDashboardView, PermPlanogramView, PermPlanogramCreate, PermPlanogramEdit,
	PermPlanogramDelete, PermPlanogramPublish, PermPlanogramApprove, PermPlanogramExport,
	PermPublicationView, PermExecutionView, PermAuditView, PermProjectView, PermProjectManage,
	PermTemplateView, PermProductView, PermProductEdit, PermCategoryView, PermCategoryManage,
	PermImportView, PermImportCreate, PermImportExecute, PermQueryView, PermFixtureView,
	PermImageView, PermImageManage, PermStoreView, PermStoreManage, PermClusterView,
	PermClusterManage, PermFixtureManage, PermUserManage, PermReportView, PermReportExport,
	PermPlatformManage,
}

// Papéis do contrato. O papel orienta a apresentação (ex.: painel de operador);
// o que vale para autorização são as permissões gravadas no vínculo.
const (
	RolePlatformAdmin = "platform-admin"
	RoleCompanyAdmin  = "company-admin"
	RoleManager       = "manager"
	RolePlanner       = "planner"
	RoleAnalyst       = "analyst"
	RoleApprover      = "approver"
	RoleStoreManager  = "store-manager"
	RoleOperator      = "operator"
	RoleAuditor       = "auditor"
)

var draftViewPermissions = []string{PermPlanogramView, PermStoreView, PermProductView}

var approvalPermissions = []string{PermPlanogramView, PermStoreView, PermPlanogramApprove}

// RolePermissions devolve o preset de permissões de um papel, usado ao criar um
// vínculo. Os presets de gestora, operador, planogramador e aprovadora são os
// mesmos da demonstração (src/mocks/data.ts).
func RolePermissions(role string) []string {
	switch role {
	case RolePlatformAdmin:
		return append([]string(nil), AllPermissions...)
	case RoleCompanyAdmin, RoleManager:
		out := make([]string, 0, len(AllPermissions)-1)
		for _, p := range AllPermissions {
			if p != PermPlatformManage {
				out = append(out, p)
			}
		}
		return out
	case RolePlanner:
		return append(append([]string(nil), draftViewPermissions...),
			PermPlanogramCreate, PermPlanogramEdit, PermPlanogramDelete, PermPlanogramExport,
			PermProductEdit, PermImageView, PermFixtureView, PermImportView, PermImportCreate,
			PermImportExecute)
	case RoleApprover:
		return append([]string(nil), approvalPermissions...)
	case RoleOperator, RoleStoreManager:
		return []string{
			PermDashboardView, PermPlanogramView, PermPublicationView, PermExecutionView,
			PermStoreView, PermClusterView, PermProductView, PermCategoryView, PermImageView,
			PermFixtureView,
		}
	case RoleAnalyst:
		return []string{
			PermDashboardView, PermPlanogramView, PermPublicationView, PermExecutionView,
			PermStoreView, PermClusterView, PermProductView, PermCategoryView, PermImageView,
			PermFixtureView, PermQueryView, PermReportView, PermReportExport,
		}
	case RoleAuditor:
		return []string{
			PermDashboardView, PermPlanogramView, PermPublicationView, PermExecutionView,
			PermAuditView, PermStoreView, PermProductView, PermReportView,
		}
	default:
		return nil
	}
}

// ValidRole diz se o papel existe no contrato.
func ValidRole(role string) bool {
	switch role {
	case RolePlatformAdmin, RoleCompanyAdmin, RoleManager, RolePlanner, RoleAnalyst,
		RoleApprover, RoleStoreManager, RoleOperator, RoleAuditor:
		return true
	}
	return false
}
