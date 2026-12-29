package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// planning: projetos, rascunhos e documento do planograma. Referência:
// src/mocks/planning-handlers.ts, com src/contracts/planning*.ts e o motor de
// validação portado em planning_engine.go.
//
// O DraftDocument fica em planograms.document; planogram_stores guarda a loja e
// project_id o projeto. Toda escrita trava a linha do planograma (FOR UPDATE) e
// confere a revisão do documento, como o mock confere a revisão em memória.

func (a *API) planningRoutes() []Route {
	return []Route{
		get("/planogram-categories", draftView(), a.listPlanogramCategories),
		get("/stores/{id}/planogram-references", draftView(), a.listPlanogramReferences),
		get("/projects", perms(PermProjectView, PermStoreView), a.listProjects),
		get("/projects/{id}", perms(PermProjectView, PermStoreView), a.getProject),
		post("/projects", perms(PermProjectView, PermStoreView, PermProjectManage), a.createProject),
		patch("/projects/{id}", perms(PermProjectView, PermStoreView, PermProjectManage), a.updateProject),
		post("/planograms", draftView(PermPlanogramCreate), a.createDraft),
		get("/planograms/{id}/draft", draftView(), a.getDraft),
		put("/planograms/{id}/draft", draftView(PermPlanogramEdit), a.saveDraft),
		post("/planograms/{id}/duplicate", draftView(PermPlanogramCreate), a.duplicateDraft),
		post("/planograms/{id}/reopen", draftView(PermPlanogramEdit), a.reopenDraft),
		del("/planograms/{id}", draftView(PermPlanogramDelete), a.deleteDraft),
	}
}

// draftView é o acesso de leitura do editor (draftViewPermissions) mais extra.
func draftView(extra ...string) []string {
	return append(append([]string{}, draftViewPermissions...), extra...)
}

// draftStructureName é o nome da estrutura dos rascunhos sem alocação.
const draftStructureName = "Estrutura do planograma"

func errDraftUnavailable() *Error {
	return errNotFound("DRAFT_NOT_FOUND", "Rascunho indisponível no contexto selecionado.")
}

func errReferenceUnavailable() *Error {
	return errNotFound("REFERENCE_NOT_FOUND", "O planograma de referência está indisponível nesta loja.")
}

func errDraftProjectForbidden() *Error {
	return Fail(http.StatusForbidden, "FORBIDDEN", "Você não tem acesso ao projeto deste rascunho.")
}

func errInvalidDraftCategory() *Error {
	return errInvalid("INVALID_DRAFT_CATEGORY", "Selecione uma categoria dos produtos disponíveis.")
}

// ---------------------------------------------------------------- leitura do rascunho

// draftState é o resultado de draftInScope(): planograma com documento, projeto
// (quando houver) e a projeção do resumo.
type draftState struct {
	row       planogramRow
	planogram Planogram
	document  DraftDocument
	project   *projectRow
}

func (s *draftState) projectStatus() string {
	if s.project == nil {
		return ""
	}
	return s.project.Status
}

func (s *draftState) draft() PlanogramDraft {
	return PlanogramDraft{Planogram: s.planogram, Document: s.document, ProjectStatus: s.projectStatus()}
}

// loadDraft é draftInScope(): o planograma precisa ter documento, o projeto
// vinculado precisa existir e a loja do documento precisa estar na seleção.
// Devolve nil quando o rascunho está indisponível; cada rota escolhe o código.
// Com lock, trava o planograma (FOR UPDATE) e o projeto (FOR SHARE) até o fim
// da transação.
func (a *API) loadDraft(db *gorm.DB, scope *Scope, id string, lock bool) (*draftState, error) {
	q := db.Where("company_id = ? AND id = ? AND document IS NOT NULL", scope.CompanyID, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []planogramRow
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar rascunho", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	document, err := decodeDraftDocument(row.Document.V)
	if err != nil {
		return nil, internal("ler documento do planograma", err)
	}
	var project *projectRow
	if row.ProjectID != nil {
		pq := db.Where("company_id = ? AND id = ?", scope.CompanyID, *row.ProjectID)
		if lock {
			pq = pq.Clauses(clause.Locking{Strength: "SHARE"})
		}
		var projects []projectRow
		if err := pq.Limit(1).Find(&projects).Error; err != nil {
			return nil, internal("buscar projeto do rascunho", err)
		}
		if len(projects) == 0 {
			return nil, nil
		}
		project = &projects[0]
	}
	if !scope.InStores(document.StoreID) {
		return nil, nil
	}
	planogram, err := planningPlanogram(db, row)
	if err != nil {
		return nil, err
	}
	return &draftState{row: row, planogram: planogram, document: document, project: project}, nil
}

// planningPlanogram projeta o resumo com as lojas, lendo pela conexão recebida
// (dentro da transação, enxerga o que ela acabou de gravar).
func planningPlanogram(db *gorm.DB, row planogramRow) (Planogram, error) {
	var storeIDs []string
	if err := db.Raw("SELECT store_id FROM planogram_stores WHERE planogram_id = ? ORDER BY seq", row.ID).
		Scan(&storeIDs).Error; err != nil {
		return Planogram{}, internal("buscar lojas do planograma", err)
	}
	return row.planogram(storeIDs), nil
}

// rereadPlanogram relê o planograma gravado na transação: a resposta sai igual
// à leitura seguinte (data com a precisão e o fuso do banco).
func rereadPlanogram(tx *gorm.DB, id string) (Planogram, error) {
	var row planogramRow
	if err := tx.Where("id = ?", id).Take(&row).Error; err != nil {
		return Planogram{}, internal("reler planograma", err)
	}
	return planningPlanogram(tx, row)
}

func planningStoreActive(db *gorm.DB, companyID, id string) (bool, error) {
	var count int64
	if err := db.Model(&storeRow{}).Where("company_id = ? AND id = ? AND active", companyID, id).Count(&count).Error; err != nil {
		return false, internal("buscar loja", err)
	}
	return count > 0, nil
}

func encodeDraftDocument(document DraftDocument) (string, error) {
	document.normalize()
	data, err := json.Marshal(document)
	if err != nil {
		return "", internal("gravar documento do planograma", err)
	}
	return string(data), nil
}

// nextDraftCode é nextCode(): PL-R0001, PL-R0002… por empresa. O contador fica
// em planogram_draft_counters e não volta quando um rascunho é excluído.
func nextDraftCode(tx *gorm.DB, companyID string) (string, error) {
	var number int64
	if err := tx.Raw(`INSERT INTO planogram_draft_counters (company_id, last_number) VALUES (?, 1)
		ON CONFLICT (company_id) DO UPDATE SET last_number = planogram_draft_counters.last_number + 1
		RETURNING last_number`, companyID).Scan(&number).Error; err != nil {
		return "", internal("numerar rascunho", err)
	}
	return fmt.Sprintf("PL-R%04d", number), nil
}

// insertDraft grava um planograma novo em rascunho, com documento e loja.
func insertDraft(tx *gorm.DB, companyID string, row planogramRow, storeID string, document DraftDocument) error {
	data, err := encodeDraftDocument(document)
	if err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO planograms (id, company_id, code, name, category, owner, version, status, project_id, document, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, 'draft', ?, ?, ?)`,
		row.ID, companyID, row.Code, row.Name, row.Category, row.Owner, row.ProjectID, data, row.UpdatedAt,
	).Error; err != nil {
		return internal("criar planograma", err)
	}
	if err := tx.Exec("INSERT INTO planogram_stores (planogram_id, store_id) VALUES (?, ?)", row.ID, storeID).Error; err != nil {
		return internal("vincular loja ao planograma", err)
	}
	return nil
}

// ---------------------------------------------------------------- categorias e referências

// planogramCategories é productCategories(): categorias ativas presentes nos
// produtos ativos, em ordem alfabética do português.
func planogramCategories(db *gorm.DB, companyID string) ([]string, error) {
	var names []string
	if err := db.Raw(`SELECT DISTINCT p.category FROM products p
		JOIN categories c ON c.company_id = p.company_id AND c.name = p.category AND c.active
		WHERE p.company_id = ? AND p.active`, companyID).Scan(&names).Error; err != nil {
		return nil, internal("listar categorias dos produtos", err)
	}
	collator := collate.New(language.BrazilianPortuguese)
	sort.SliceStable(names, func(i, j int) bool { return collator.CompareString(names[i], names[j]) < 0 })
	return nonNil(names), nil
}

func (a *API) listPlanogramCategories(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	names, err := planogramCategories(a.db.WithContext(ctx), scopeFrom(ctx).CompanyID)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, names)
}

func (a *API) listPlanogramReferences(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	storeID := chi.URLParam(r, "id")
	if !scope.InStores(storeID) {
		return errReferenceUnavailable()
	}
	active, err := planningStoreActive(db, scope.CompanyID, storeID)
	if err != nil {
		return err
	}
	if !active {
		return errReferenceUnavailable()
	}
	// O mock lê o parâmetro como veio, sem aparar.
	category := r.URL.Query().Get("category")
	categories, err := planogramCategories(db, scope.CompanyID)
	if err != nil {
		return err
	}
	if category == "" || !slices.Contains(categories, category) {
		return errInvalidDraftCategory()
	}

	sql := `SELECT id, name, code, updated_at, (document->>'revision')::bigint AS revision
		FROM planograms
		WHERE company_id = ? AND category = ? AND document IS NOT NULL AND document->>'storeId' = ?
		  AND jsonb_path_exists(document, '$.equipment.geometry.modules[*].shelves[0]')`
	if !scope.Can(PermProjectView) {
		sql += " AND project_id IS NULL"
	}
	var references []PlanogramReference
	if err := db.Raw(sql, scope.CompanyID, category, storeID).Scan(&references).Error; err != nil {
		return internal("listar planogramas de referência", err)
	}
	collator := collate.New(language.BrazilianPortuguese)
	sort.SliceStable(references, func(i, j int) bool {
		left, right := references[i], references[j]
		if !left.UpdatedAt.Equal(right.UpdatedAt) {
			return left.UpdatedAt.After(right.UpdatedAt)
		}
		return collator.CompareString(left.Code, right.Code) < 0
	})
	return writeJSON(w, r, http.StatusOK, paginate(nonNilReferences(references), pageParams(r)))
}

func nonNilReferences(items []PlanogramReference) []PlanogramReference {
	if items == nil {
		return []PlanogramReference{}
	}
	return items
}

// ---------------------------------------------------------------- criação

// draftLayout é o resultado de createLayout(): estrutura, exposições iniciais,
// categoria e origem da cópia.
type draftLayout struct {
	category   string
	equipment  DraftEquipment
	placements []Placement
	source     *DraftSource
}

// copyDraftLayout é copyLayout(): estrutura sem modelo nem alocação, geometria
// com nova revisão e exposições com novos IDs (as medidas registradas vão junto).
func copyDraftLayout(document DraftDocument) (DraftEquipment, []Placement) {
	geometry := document.Equipment.Geometry
	geometry.Revision = newID()
	geometry.Modules = draftModulesNonNil(draftCloneModules(geometry.Modules))
	placements := make([]Placement, len(document.Placements))
	for i, placement := range document.Placements {
		placement.ID = newID()
		placements[i] = placement
	}
	return DraftEquipment{Name: draftStructureName, Geometry: geometry}, placements
}

// createDraftLayout é createLayout(): modelo vazio, cópia de referência com
// revisão conferida ou, no cadastro anterior, a geometria da alocação.
func (a *API) createDraftLayout(tx *gorm.DB, scope *Scope, fields draftCreate) (draftLayout, error) {
	if fields.AssignmentID != "" {
		if !scope.Can(PermFixtureView) {
			return draftLayout{}, Fail(http.StatusForbidden, "FORBIDDEN", "Você não tem acesso à alocação.")
		}
		return assignedDraftEquipment(tx, scope.CompanyID, fields.StoreID, fields.AssignmentID)
	}

	categories, err := planogramCategories(tx, scope.CompanyID)
	if err != nil {
		return draftLayout{}, err
	}
	if !slices.Contains(categories, fields.Category) {
		return draftLayout{}, errInvalidDraftCategory()
	}
	if fields.Blank {
		dimensions := defaultDraftDimensions
		return draftLayout{
			category:   fields.Category,
			placements: []Placement{},
			equipment: DraftEquipment{
				Name: draftStructureName,
				Geometry: DraftEquipmentGeometry{
					Revision: newID(), Dimensions: dimensions, Modules: DefaultModules(newID(), dimensions, 5),
				},
			},
		}, nil
	}

	origin := fields.Source
	reference, err := a.loadDraft(tx, scope, origin.PlanogramID, false)
	if err != nil {
		return draftLayout{}, err
	}
	if reference == nil || reference.document.StoreID != origin.StoreID || reference.row.Category != fields.Category ||
		!draftHasShelves(reference.document.Equipment.Geometry.Modules) {
		return draftLayout{}, errReferenceUnavailable()
	}
	active, err := planningStoreActive(tx, scope.CompanyID, origin.StoreID)
	if err != nil {
		return draftLayout{}, err
	}
	if !active || (reference.row.ProjectID != nil && !scope.Can(PermProjectView)) {
		return draftLayout{}, errReferenceUnavailable()
	}
	if reference.document.Revision != origin.Revision {
		return draftLayout{}, errConflict("STALE_REFERENCE", "O planograma de referência mudou. Atualize a lista e selecione a revisão atual.")
	}
	equipment, placements := copyDraftLayout(reference.document)
	return draftLayout{category: fields.Category, equipment: equipment, placements: placements, source: origin}, nil
}

// assignedDraftEquipment é assignedEquipment(): a alocação ativa da loja, com
// modelo ativo e geometria configurada com prateleiras. O documento guarda uma
// cópia da geometria; mudanças posteriores no modelo não o alteram.
func assignedDraftEquipment(tx *gorm.DB, companyID, storeID, assignmentID string) (draftLayout, error) {
	var rows []struct {
		Aisle            string
		Position         string
		Category         string
		FixtureID        string
		Name             string
		Width            float64
		Height           float64
		Depth            float64
		GeometryRevision *string
		Modules          JSON[[]FixtureModule]
		UpdatedAt        time.Time
	}
	if err := tx.Raw(`SELECT sf.aisle, sf.position, sf.category, f.id AS fixture_id, f.name, f.width, f.height, f.depth,
			f.geometry_revision, f.modules, f.updated_at
		FROM store_fixtures sf JOIN fixtures f ON f.id = sf.fixture_id AND f.company_id = sf.company_id
		WHERE sf.company_id = ? AND sf.id = ? AND sf.store_id = ? AND sf.active AND f.active`,
		companyID, assignmentID, storeID).Scan(&rows).Error; err != nil {
		return draftLayout{}, internal("buscar alocação", err)
	}
	if len(rows) == 0 {
		return draftLayout{}, errInvalid("INVALID_DRAFT_EQUIPMENT", "Selecione uma alocação ativa da loja.")
	}
	row := rows[0]
	if row.Modules.V == nil || !draftHasShelves(row.Modules.V) {
		return draftLayout{}, errInvalid("INVALID_DRAFT_EQUIPMENT", "O equipamento precisa de geometria configurada com prateleiras.")
	}
	// fixtureGeometry() usa o updatedAt do modelo quando não há revisão gravada.
	revision := row.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z")
	if row.GeometryRevision != nil {
		revision = *row.GeometryRevision
	}
	category := row.Category
	if category == "" {
		category = "Sem categoria"
	}
	return draftLayout{
		category:   category,
		placements: []Placement{},
		equipment: DraftEquipment{
			FixtureID: row.FixtureID, AssignmentID: assignmentID, Name: row.Name,
			Aisle: row.Aisle, Position: row.Position,
			Geometry: DraftEquipmentGeometry{
				Revision:   revision,
				Dimensions: Dimensions{Width: row.Width, Height: row.Height, Depth: row.Depth},
				Modules:    draftModulesNonNil(draftCloneModules(row.Modules.V)),
			},
		},
	}, nil
}

func (a *API) createDraft(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	const invalidMessage = "Revise o nome, a loja e a origem do rascunho."
	var body draftCreateBody
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_DRAFT", invalidMessage)
	}
	fields, ok := body.parse()
	if !ok {
		return errInvalid("INVALID_DRAFT", invalidMessage)
	}
	if fields.ProjectID != nil && !scope.Can(PermProjectView) {
		return Fail(http.StatusForbidden, "FORBIDDEN", "Você não tem permissão para vincular um projeto.")
	}

	var result PlanogramDraft
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var project *projectRow
		if fields.ProjectID != nil {
			// FOR SHARE: uma edição concorrente do projeto (lojas, arquivamento)
			// espera este rascunho e o enxerga ao conferir as lojas em uso.
			found, err := a.findProject(tx, scope, *fields.ProjectID, "SHARE")
			if err != nil {
				return err
			}
			if found == nil {
				return errProjectUnavailable()
			}
			if found.Status == "archived" {
				return errInvalid("PROJECT_ARCHIVED", "Reative o projeto para criar um planograma.")
			}
			project = found
		}
		active, err := planningStoreActive(tx, scope.CompanyID, fields.StoreID)
		if err != nil {
			return err
		}
		if (project != nil && !slices.Contains(project.StoreIDs.V, fields.StoreID)) || !scope.InStores(fields.StoreID) || !active {
			message := "Selecione uma loja ativa do contexto selecionado."
			if project != nil {
				message = "Selecione uma loja ativa e vinculada ao projeto."
			}
			return errInvalid("INVALID_DRAFT_STORE", message)
		}
		layout, err := a.createDraftLayout(tx, scope, fields)
		if err != nil {
			return err
		}

		code, err := nextDraftCode(tx, scope.CompanyID)
		if err != nil {
			return err
		}
		// category ?? project?.category ?? layout.category; owner: primeiro
		// responsável do projeto ou quem cria.
		category, owner := fields.Category, scope.Principal.Name
		if category == "" && project != nil {
			category = project.Category
		}
		if category == "" {
			category = layout.category
		}
		if project != nil && len(project.Owners.V) > 0 {
			owner = project.Owners.V[0]
		}
		row := planogramRow{
			ID: newID(), Code: code, Name: fields.Name, Category: category, Owner: owner,
			ProjectID: fields.ProjectID, UpdatedAt: a.now(),
		}
		document := DraftDocument{
			SchemaVersion: 1, Units: "mm", Revision: 1, StoreID: fields.StoreID,
			Equipment: layout.equipment, Placements: layout.placements, Source: layout.source,
		}
		document.normalize()
		if err := insertDraft(tx, scope.CompanyID, row, fields.StoreID, document); err != nil {
			return err
		}
		planogram, err := rereadPlanogram(tx, row.ID)
		if err != nil {
			return err
		}
		result = PlanogramDraft{Planogram: planogram, Document: document}
		if project != nil {
			result.ProjectStatus = project.Status
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusCreated, result)
}

// ---------------------------------------------------------------- leitura e gravação

func (a *API) getDraft(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	current, err := a.loadDraft(a.db.WithContext(ctx), scope, chi.URLParam(r, "id"), false)
	if err != nil {
		return err
	}
	if current != nil && current.row.ProjectID != nil && !scope.Can(PermProjectView) {
		return errDraftProjectForbidden()
	}
	if current == nil {
		return errDraftUnavailable()
	}
	return writeJSON(w, r, http.StatusOK, current.draft())
}

// registerPlacements monta as exposições gravadas. Uma exposição que já existia
// (pelo ID ou por copiedFrom) com o mesmo produto conserva as medidas
// registradas; as demais registram SKU, nome e medidas do cadastro atual, que
// precisa estar ativo e com dimensões.
func registerPlacements(tx *gorm.DB, companyID string, previous []Placement, writes []draftPlacementWrite) ([]Placement, error) {
	saved := make(map[string]Placement, len(previous))
	for _, placement := range previous {
		saved[placement.ID] = placement
	}
	kept := make([]*PlacementProduct, len(writes))
	var lookup []string
	for i, write := range writes {
		match, ok := saved[write.ID]
		if !ok && write.CopiedFrom != "" {
			match, ok = saved[write.CopiedFrom]
		}
		if ok && match.ProductID == write.ProductID {
			product := match.Product
			kept[i] = &product
			continue
		}
		lookup = append(lookup, write.ProductID)
	}

	products := map[string]productRow{}
	if len(lookup) > 0 {
		var rows []productRow
		if err := tx.Where("company_id = ? AND id IN ?", companyID, planningUnique(lookup)).Find(&rows).Error; err != nil {
			return nil, internal("buscar produtos das exposições", err)
		}
		for _, row := range rows {
			products[row.ID] = row
		}
	}

	placements := make([]Placement, len(writes))
	for i, write := range writes {
		placement := write.Placement
		if kept[i] != nil {
			placement.Product = *kept[i]
		} else {
			item, ok := products[write.ProductID]
			if !ok || !item.Active || item.Width == nil || item.Height == nil || item.Depth == nil {
				return nil, errInvalid("PRODUCT_UNAVAILABLE", "Use produtos ativos com dimensões cadastradas.")
			}
			placement.Product = PlacementProduct{
				SKU: item.SKU, Name: item.Name,
				Dimensions: Dimensions{Width: *item.Width, Height: *item.Height, Depth: *item.Depth},
			}
		}
		placements[i] = placement
	}
	return placements, nil
}

func (a *API) saveDraft(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	id := chi.URLParam(r, "id")
	const invalidMessage = "Revise as posições e quantidades das exposições."
	var body draftWriteBody
	bodyErr := decode(r, &body)

	var result PlanogramDraft
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := a.loadDraft(tx, scope, id, true)
		if err != nil {
			return err
		}
		if current == nil {
			return errDraftUnavailable()
		}
		if current.row.ProjectID != nil && !scope.Can(PermProjectView) {
			return errDraftProjectForbidden()
		}
		if current.projectStatus() == "archived" || current.row.Status != "draft" {
			return errInvalid("DRAFT_READ_ONLY", "Este rascunho está disponível para consulta.")
		}
		if bodyErr != nil {
			return invalidBody(bodyErr, "INVALID_DRAFT", invalidMessage)
		}
		write, ok := body.parse()
		if !ok {
			return errInvalid("INVALID_DRAFT", invalidMessage)
		}
		if write.Revision != current.document.Revision {
			return errConflict("STALE_DRAFT", "O rascunho mudou. Carregue a versão atual antes de salvar novamente.")
		}

		placements, err := registerPlacements(tx, scope.CompanyID, current.document.Placements, write.Placements)
		if err != nil {
			return err
		}
		equipment := current.document.Equipment
		if write.Geometry != nil {
			if issue := draftGeometryIssue(write.Geometry.Dimensions, write.Geometry.Modules); issue != "" {
				return errInvalid("INVALID_DRAFT_GEOMETRY", issue)
			}
			equipment.Geometry = DraftEquipmentGeometry{
				Revision: newID(), Dimensions: write.Geometry.Dimensions, Modules: write.Geometry.Modules,
			}
		}
		if issue := draftLayoutIssue(draftShelfIndex(equipment.Geometry.Modules), placements); issue != "" {
			return errInvalid("INVALID_DRAFT_LAYOUT", issue)
		}

		document := current.document
		document.Revision++
		document.Equipment = equipment
		document.Placements = placements
		data, err := encodeDraftDocument(document)
		if err != nil {
			return err
		}
		if err := tx.Exec("UPDATE planograms SET document = ?, updated_at = ? WHERE id = ?", data, a.now(), id).Error; err != nil {
			return internal("salvar rascunho", err)
		}
		planogram, err := rereadPlanogram(tx, id)
		if err != nil {
			return err
		}
		document.normalize()
		result = PlanogramDraft{Planogram: planogram, Document: document, ProjectStatus: current.projectStatus()}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, result)
}

// ---------------------------------------------------------------- duplicar, reabrir e excluir

func (a *API) duplicateDraft(w http.ResponseWriter, r *http.Request) error {
	return a.manageDraft(w, r, "duplicate")
}

func (a *API) reopenDraft(w http.ResponseWriter, r *http.Request) error {
	return a.manageDraft(w, r, "reopen")
}

func (a *API) deleteDraft(w http.ResponseWriter, r *http.Request) error {
	return a.manageDraft(w, r, "delete")
}

// manageDraft é manageDraft() do mock: revisão (422), rascunho no escopo (404),
// projeto (403), revisão atual (409); depois a cópia, ou a checagem de
// publicação e projeto arquivado antes de reabrir ou excluir.
func (a *API) manageDraft(w http.ResponseWriter, r *http.Request, action string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	id := chi.URLParam(r, "id")
	const invalidMessage = "Revise os dados e a revisão do planograma."

	var body draftRevisionBody
	var revision int
	var ok bool
	if action == "delete" {
		// A exclusão lê Number(revision) da query.
		value := planningJSNumber(r.URL.Query().Get("revision"))
		revision, ok = planningRevision(&value)
	} else {
		if err := decode(r, &body); err != nil {
			return invalidBody(err, "INVALID_DRAFT", invalidMessage)
		}
		revision, ok = planningRevision(body.Revision)
	}
	if !ok {
		return errInvalid("INVALID_DRAFT", invalidMessage)
	}

	status := http.StatusOK
	var result *PlanogramDraft
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := a.loadDraft(tx, scope, id, action != "duplicate")
		if err != nil {
			return err
		}
		if current == nil {
			return errDraftUnavailable()
		}
		if current.row.ProjectID != nil && !scope.Can(PermProjectView) {
			return errDraftProjectForbidden()
		}
		if revision != current.document.Revision {
			return errConflict("STALE_DRAFT", "O planograma mudou. Atualize a página para obter a revisão atual.")
		}
		now := a.now()

		if action == "duplicate" {
			name, valid := planningText(body.Name, 1, 120)
			if !valid {
				return errInvalid("INVALID_DRAFT", "Informe o nome da cópia.")
			}
			storeID := current.document.StoreID
			active, err := planningStoreActive(tx, scope.CompanyID, storeID)
			if err != nil {
				return err
			}
			if !active {
				return errInvalid("INVALID_DRAFT_STORE", "A loja precisa estar ativa para receber a cópia.")
			}
			equipment, placements := copyDraftLayout(current.document)
			code, err := nextDraftCode(tx, scope.CompanyID)
			if err != nil {
				return err
			}
			// A cópia não herda o projeto e passa a ser de quem duplicou.
			row := planogramRow{
				ID: newID(), Code: code, Name: name, Category: current.row.Category,
				Owner: scope.Principal.Name, UpdatedAt: now,
			}
			document := DraftDocument{
				SchemaVersion: 1, Units: "mm", Revision: 1, StoreID: storeID,
				Equipment: equipment, Placements: placements,
				Source: &DraftSource{Kind: "copy", StoreID: storeID, PlanogramID: id, Revision: current.document.Revision},
			}
			document.normalize()
			if err := insertDraft(tx, scope.CompanyID, row, storeID, document); err != nil {
				return err
			}
			planogram, err := rereadPlanogram(tx, row.ID)
			if err != nil {
				return err
			}
			result = &PlanogramDraft{Planogram: planogram, Document: document}
			status = http.StatusCreated
			return nil
		}

		var published bool
		if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM publications WHERE company_id = ? AND planogram_id = ?)",
			scope.CompanyID, id).Scan(&published).Error; err != nil {
			return internal("conferir publicações do planograma", err)
		}
		if current.projectStatus() == "archived" || published {
			return errConflict("DRAFT_READ_ONLY", "A publicação ou o projeto arquivado bloqueia esta operação.")
		}
		switch {
		case action == "reopen" && current.row.Status == "approved":
			// Mesmo cadastro, nova versão e nova revisão; a última decisão fica no
			// resumo (latestApproval).
			document := current.document
			document.Revision++
			data, err := encodeDraftDocument(document)
			if err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE planograms SET status = 'draft', version = version + 1, document = ?, updated_at = ?
				WHERE id = ?`, data, now, id).Error; err != nil {
				return internal("reabrir planograma", err)
			}
			planogram, err := rereadPlanogram(tx, id)
			if err != nil {
				return err
			}
			result = &PlanogramDraft{Planogram: planogram, Document: document, ProjectStatus: current.projectStatus()}
			return nil
		case action == "delete" && (current.row.Status == "draft" || current.row.Status == "approved"):
			// O histórico de aprovações fica: approvals não referencia o planograma.
			if err := tx.Exec("DELETE FROM planograms WHERE id = ?", id).Error; err != nil {
				return internal("excluir planograma", err)
			}
			status = http.StatusNoContent
			return nil
		}
		return errConflict("DRAFT_READ_ONLY", "O status atual do planograma bloqueia esta operação.")
	})
	if err != nil {
		return err
	}
	if status == http.StatusNoContent {
		return noContent(w)
	}
	return writeJSON(w, r, status, result)
}
