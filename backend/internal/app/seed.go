package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/storage"
)

// Dados de demonstração. Porta fiel de src/mocks/data.ts e
// src/mocks/operations-data.ts: mesmos IDs, nomes, quantidades e regras, para
// a interface (e os testes e2e) se comportarem igual contra a API real.
//
// Contas (senha DemoPassword):
//   mariana@     gestora na Rede Horizonte e operadora no Mercado Aurora
//   lucas@       operador no Mercado Aurora
//   planogramador@, aprovador@   fluxo de rascunho e aprovação na Rede Horizonte
//   bloqueada@   conta bloqueada (423)
//   mfa@         exige MFA; o código vem de `go run ./cmd/cli totp --email mfa@...`
//   verificar@   exige verificação de e-mail; token de demonstração `demonstracao`

const (
	DemoPassword    = "Prateleira123!"
	DemoMFASecret   = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP" //nolint:gosec // G101: segredo público da conta de demonstração mfa@
	demoVerifyToken = "demonstracao"
)

var demoCategories = []string{
	"Refrigerantes", "Cafés", "Biscoitos", "Higiene pessoal", "Cervejas",
	"Limpeza", "Mercearia", "Laticínios", "Congelados",
}

var demoLocations = [][4]string{
	{"Paulista", "São Paulo", "SP", "Capital"},
	{"Vila Madalena", "São Paulo", "SP", "Capital"},
	{"Pinheiros", "São Paulo", "SP", "Capital"},
	{"Cambuí", "Campinas", "SP", "Interior"},
	{"Centro", "Jundiaí", "SP", "Interior"},
	{"Parque Industrial", "Sorocaba", "SP", "Interior"},
	{"Santa Felicidade", "Curitiba", "PR", "Sul"},
	{"Batel", "Curitiba", "PR", "Sul"},
	{"Ipiranga", "São Paulo", "SP", "Capital"},
	{"Moema", "São Paulo", "SP", "Capital"},
	{"Taquaral", "Campinas", "SP", "Interior"},
	{"Centro", "Londrina", "PR", "Sul"},
}

var demoHighlights = []string{
	"Refrigerantes – Linha regular", "Cafés e cappuccinos", "Biscoitos e cookies",
	"Higiene oral", "Cervejas especiais", "Cuidados com a casa", "Mercearia básica",
	"Iogurtes e sobremesas", "Congelados – Sortimento",
}

type productSample struct {
	lines, sizes []string
	brand        string
}

var demoProductSamples = map[string]productSample{
	"Refrigerantes":   {[]string{"Cola original", "Guaraná", "Laranja", "Cola zero"}, []string{"350 ml", "1,5 L", "2 L"}, "Boa Fonte"},
	"Cafés":           {[]string{"Café torrado e moído", "Café extraforte", "Café especial"}, []string{"250 g", "500 g", "1 kg"}, "Serra Clara"},
	"Biscoitos":       {[]string{"Biscoito amanteigado", "Cookie com gotas", "Biscoito integral"}, []string{"100 g", "160 g", "240 g"}, "Casa do Trigo"},
	"Higiene pessoal": {[]string{"Creme dental menta", "Shampoo neutro", "Sabonete líquido"}, []string{"90 g", "200 ml", "350 ml"}, "Viva Bem"},
	"Cervejas":        {[]string{"Lager", "Pilsen", "IPA"}, []string{"269 ml", "350 ml", "473 ml"}, "Vale do Malte"},
	"Limpeza":         {[]string{"Detergente neutro", "Limpador multiuso", "Desinfetante floral"}, []string{"500 ml", "1 L", "2 L"}, "Casa Limpa"},
	"Mercearia":       {[]string{"Arroz tipo 1", "Feijão carioca", "Aveia em flocos"}, []string{"500 g", "1 kg", "2 kg"}, "Boa Safra"},
	"Laticínios":      {[]string{"Iogurte natural", "Iogurte de morango", "Bebida láctea"}, []string{"170 g", "400 g", "900 g"}, "Leite da Serra"},
	"Congelados":      {[]string{"Mix de vegetais", "Pão de queijo", "Batata em palitos"}, []string{"300 g", "500 g", "1 kg"}, "Frio do Vale"},
}

type fixtureTemplate struct {
	name, kind string
	dims       Dimensions
	shelves    int
}

var demoFixtures = []fixtureTemplate{
	{"Gôndola central", "gondola", Dimensions{1250, 1650, 480}, 5},
	{"Gôndola de parede", "gondola", Dimensions{1000, 2100, 520}, 6},
	{"Ponta promocional", "endcap", Dimensions{900, 1600, 420}, 4},
	{"Refrigerador vertical", "cooler", Dimensions{1400, 2100, 750}, 5},
	{"Ilha de congelados", "freezer", Dimensions{1800, 880, 850}, 2},
	{"Expositor de balcão", "display", Dimensions{680, 1000, 320}, 3},
}

// demoGTIN é o demoGtin() do mock: prefixo 200, número e dígito verificador.
func demoGTIN(index int) string {
	base := fmt.Sprintf("200%09d", index)
	sum := 0
	for i := len(base) - 1; i >= 0; i-- {
		weight := 1
		if (len(base)-1-i)%2 == 0 {
			weight = 3
		}
		sum += int(base[i]-'0') * weight
	}
	return base + fmt.Sprint((10-sum%10)%10)
}

// DefaultModules é o defaultModules() do motor de geometria
// (src/engine/fixture-geometry.ts): um módulo do tamanho do equipamento e
// prateleiras distribuídas por igual.
func DefaultModules(id string, dims Dimensions, shelfCount int) []FixtureModule {
	limit := func(mm float64) int64 { return int64(math.Floor(mm*100 + 1e-7)) }
	mm := func(ticks float64) float64 { return ticks / 100 }
	heightTicks, widthTicks, depthTicks := limit(dims.Height), limit(dims.Width), limit(dims.Depth)
	count := int64(shelfCount)
	if heightTicks < count {
		count = heightTicks
	}
	interval := float64(heightTicks) / float64(count+1)
	thickness := mm(math.Max(1, math.Min(2500, math.Floor(interval/5))))
	shelves := make([]FixtureShelf, count)
	for i := range shelves {
		shelves[i] = FixtureShelf{
			ID:        fmt.Sprintf("%s-shelf-%d", id, i+1),
			Name:      fmt.Sprintf("Prateleira %d", i+1),
			Elevation: mm(math.Floor(float64(i+1) * interval)),
			Width:     mm(float64(widthTicks)),
			Depth:     mm(float64(depthTicks)),
			Thickness: thickness,
		}
	}
	return []FixtureModule{{
		ID: id + "-module-1", Name: "Módulo 1",
		Width: mm(float64(widthTicks)), Height: mm(float64(heightTicks)), Depth: mm(float64(depthTicks)),
		Shelves: shelves,
	}}
}

// Linhas de escrita do seed (sem seq: o banco numera).
type seedCompany struct {
	ID, Name, Initials string
	Owners             JSON[[]string]
}

func (seedCompany) TableName() string { return "companies" }

type seedMembership struct {
	UserID      uuid.UUID
	CompanyID   string
	Role        string
	Permissions JSON[[]string]
	Position    int
}

func (seedMembership) TableName() string { return "memberships" }

type seedCluster struct {
	ID, CompanyID, Name, NameKey, Description, Basis string
	Revision                                         int
	UpdatedAt                                        time.Time
}

func (seedCluster) TableName() string { return "clusters" }

type seedStoreCluster struct{ StoreID, ClusterID string }

func (seedStoreCluster) TableName() string { return "store_clusters" }

type seedStoreFixture struct {
	ID, CompanyID, StoreID, FixtureID, Aisle, Position, Category string
	Active                                                       bool
	Revision                                                     int
}

func (seedStoreFixture) TableName() string { return "store_fixtures" }

type seedAssortment struct {
	CompanyID, StoreID, ProductID string
	Stock                         int
	Price                         float64
	Active                        bool
}

func (seedAssortment) TableName() string { return "assortment" }

type seedPlanogramStore struct{ PlanogramID, StoreID string }

func (seedPlanogramStore) TableName() string { return "planogram_stores" }

type seedProject struct {
	ID, CompanyID, Name, Description, Objective, Category string
	StoreIDs                                              JSON[[]string] `gorm:"column:store_ids"`
	ClusterIDs                                            JSON[[]string] `gorm:"column:cluster_ids"`
	Owners                                                JSON[[]string]
	Priority, Status, StartDate, DueDate                  string
	Revision                                              int
	UpdatedAt                                             time.Time
}

func (seedProject) TableName() string { return "projects" }

type seedExecution struct {
	ID, CompanyID, PublicationID, StoreID, Status string
	ExecutionRate                                 float64
	DueAt                                         time.Time
	CompletedAt                                   *time.Time
}

func (seedExecution) TableName() string { return "executions" }

// HasDemoData diz se o seed já rodou.
func (a *API) HasDemoData(ctx context.Context) (bool, error) {
	var n int64
	err := a.db.WithContext(ctx).Raw("SELECT count(*) FROM companies").Scan(&n).Error
	return n > 0, err
}

// ResetDemo apaga todos os dados (inclusive usuários e sessões) e recria a
// demonstração. Uso: `make db-seed` com reset e POST /api/_dev/reset.
func (a *API) ResetDemo(ctx context.Context) error {
	var keys []string
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT storage_key FROM images").Scan(&keys).Error; err != nil {
			return fmt.Errorf("listar arquivos de imagem: %w", err)
		}
		if err := tx.Exec(`TRUNCATE imports, notifications, executions, publications, approvals,
			planogram_stores, planograms, projects, assortment, store_fixtures, fixtures,
			product_image_links, products, images, categories, store_clusters, clusters, stores,
			auth_challenges, memberships, sessions, companies, users RESTART IDENTITY CASCADE`).Error; err != nil {
			return fmt.Errorf("limpar dados: %w", err)
		}
		return a.seed(tx)
	})
	if err != nil {
		return err
	}
	// Os arquivos só saem depois do commit: se o reset falhar, as imagens
	// continuam válidas. Sem isto, cada teste e2e deixaria arquivos órfãos.
	if a.files != nil {
		for _, key := range keys {
			if err := a.files.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrNotFound) {
				a.log.Warn().Err(err).Str("key", key).Msg("falha ao apagar arquivo de imagem no reset")
			}
		}
	}
	return nil
}

// SeedDemo cria a demonstração em um banco vazio.
func (a *API) SeedDemo(ctx context.Context) error {
	return a.db.WithContext(ctx).Transaction(a.seed)
}

func (a *API) seed(tx *gorm.DB) error {
	now := a.now()
	hash, err := a.hasher.Hash(DemoPassword)
	if err != nil {
		return fmt.Errorf("hash da senha de demonstração: %w", err)
	}

	horizonte := RolePermissions(RoleManager)
	operator := RolePermissions(RoleOperator)
	companies := []seedCompany{
		{"horizonte", "Rede Horizonte", "RH", NewJSON([]string{"Mariana Costa", "Rafael Mendes", "Camila Duarte", "Bruno Lima"})},
		{"aurora", "Mercado Aurora", "MA", NewJSON([]string{"Lucas Ribeiro", "Júlia Nunes"})},
	}
	if err := tx.Create(&companies).Error; err != nil {
		return fmt.Errorf("empresas: %w", err)
	}

	type account struct {
		name, email, status string
		verified, mfa       bool
		memberships         []seedMembership
	}
	member := func(company, role string, permissions []string, position int) seedMembership {
		return seedMembership{CompanyID: company, Role: role, Permissions: NewJSON(permissions), Position: position}
	}
	full := []seedMembership{member("horizonte", RoleManager, horizonte, 0), member("aurora", RoleOperator, operator, 1)}
	accounts := []account{
		{"Mariana Costa", "mariana@demo.prateleira.test", "active", true, false, full},
		{"Lucas Ribeiro", "lucas@demo.prateleira.test", "active", true, false, []seedMembership{member("aurora", RoleOperator, operator, 0)}},
		{"Planogramador Demo", "planogramador@demo.prateleira.test", "active", true, false, []seedMembership{member("horizonte", RolePlanner, RolePermissions(RolePlanner), 0)}},
		{"Aprovadora Demo", "aprovador@demo.prateleira.test", "active", true, false, []seedMembership{member("horizonte", RoleApprover, RolePermissions(RoleApprover), 0)}},
		{"Conta Bloqueada", "bloqueada@demo.prateleira.test", "locked", true, false, full},
		{"Conta com MFA", "mfa@demo.prateleira.test", "active", true, true, full},
		{"Conta a Verificar", "verificar@demo.prateleira.test", "active", false, false, full},
	}
	for _, acc := range accounts {
		id := uuid.New()
		var verified *time.Time
		if acc.verified {
			verified = &now
		}
		var secret *string
		if acc.mfa {
			s := DemoMFASecret
			secret = &s
		}
		if err := tx.Exec(`INSERT INTO users (id, name, email, password_hash, status, email_verified_at, mfa_secret, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, acc.name, acc.email, hash, acc.status, verified, secret, now, now).Error; err != nil {
			return fmt.Errorf("usuário %s: %w", acc.email, err)
		}
		for _, m := range acc.memberships {
			m.UserID = id
			if err := tx.Create(&m).Error; err != nil {
				return fmt.Errorf("vínculo %s: %w", acc.email, err)
			}
		}
		if !acc.verified {
			if err := tx.Exec(`INSERT INTO auth_challenges (user_id, purpose, token_hash, expires_at, created_at)
				VALUES (?, 'verify-email', ?, ?, ?)`, id, crypto.HashToken(demoVerifyToken), now.AddDate(1, 0, 0), now).Error; err != nil {
				return fmt.Errorf("desafio de verificação: %w", err)
			}
		}
	}

	if err := a.seedTenant(tx, "horizonte", false, now); err != nil {
		return fmt.Errorf("seed da Rede Horizonte: %w", err)
	}
	if err := a.seedTenant(tx, "aurora", true, now); err != nil {
		return fmt.Errorf("seed do Mercado Aurora: %w", err)
	}
	return nil
}

func (a *API) seedTenant(tx *gorm.DB, id string, secondary bool, now time.Time) error {
	date := func(days, hours int) time.Time {
		return now.Add(-time.Duration(days*24+hours) * time.Hour)
	}
	owners := []string{"Mariana Costa", "Rafael Mendes", "Camila Duarte", "Bruno Lima"}
	prefix := "Horizonte"
	if secondary {
		owners = []string{"Lucas Ribeiro", "Júlia Nunes"}
		prefix = "Aurora"
	}

	clusters := []seedCluster{
		{ID: id + "-urban", CompanyID: id, Name: "Urbano", Basis: "region", Description: "Unidades em regiões urbanas.", Revision: 1, UpdatedAt: date(12, 0)},
		{ID: id + "-compact", CompanyID: id, Name: "Compacto", Basis: "format", Description: "Unidades com operação compacta.", Revision: 1, UpdatedAt: date(7, 0)},
		{ID: id + "-large", CompanyID: id, Name: "Grande formato", Basis: "size", Description: "Unidades de maior porte.", Revision: 1, UpdatedAt: date(3, 0)},
	}
	for i := range clusters {
		clusters[i].NameKey = normalize(clusters[i].Name)
	}
	// A lista sai em seq DESC: inserir de trás para frente mantém a ordem do mock.
	if err := tx.Create(reversed(clusters)).Error; err != nil {
		return fmt.Errorf("clusters: %w", err)
	}

	storeCount := 24
	if secondary {
		storeCount = 8
	}
	stores := make([]storeRow, storeCount)
	var storeClusters []seedStoreCluster
	for index := range stores {
		offset := 0
		if secondary {
			offset = 3
		}
		loc := demoLocations[(index+offset)%len(demoLocations)]
		compact := index >= len(demoLocations)
		name, banner, format := prefix+" "+loc[0], prefix, "Supermercado"
		if compact {
			name, banner, format = prefix+" Express "+loc[0], prefix+" Express", "Express"
		}
		code := fmt.Sprintf("%s-%03d", strings.ToUpper(prefix[:2]), index+1)
		stores[index] = storeRow{
			ID: fmt.Sprintf("%s-loja-%d", id, index+1), CompanyID: id, Code: code, CodeKey: normalize(code),
			Name: name, Banner: banner, City: loc[1], State: loc[2], Region: loc[3], Format: format,
			SalesArea: float64(650 + index*73), Owner: owners[index%len(owners)], Active: true, UpdatedAt: now,
		}
		storeClusters = append(storeClusters, seedStoreCluster{StoreID: stores[index].ID, ClusterID: clusters[index%len(clusters)].ID})
	}
	if err := tx.Create(reversed(stores)).Error; err != nil {
		return fmt.Errorf("lojas: %w", err)
	}
	if err := tx.Create(&storeClusters).Error; err != nil {
		return fmt.Errorf("lojas nos clusters: %w", err)
	}

	tenantCategories := demoCategories
	if secondary {
		tenantCategories = demoCategories[4:]
	}
	categories := make([]categoryRow, len(tenantCategories))
	for i, name := range tenantCategories {
		categories[i] = categoryRow{
			ID: fmt.Sprintf("%s-categoria-%d", id, i+1), CompanyID: id, Name: name,
			NameKey: normalize(name), Active: true, UpdatedAt: date(0, 0),
		}
	}
	if err := tx.Create(reversed(categories)).Error; err != nil {
		return fmt.Errorf("categorias: %w", err)
	}

	var products []productRow
	gtinOffset := 0
	if secondary {
		gtinOffset = 5000
	}
	for group, category := range tenantCategories {
		sample, ok := demoProductSamples[category]
		if !ok {
			continue
		}
		for li, line := range sample.lines {
			for vi, size := range sample.sizes {
				number := (group+1)*100 + li*10 + vi + 1
				ean := demoGTIN(number + gtinOffset)
				sku := fmt.Sprintf("%02d%04d", group+1, li*10+vi+1)
				p := productRow{
					ID: fmt.Sprintf("%s-produto-%d", id, number), CompanyID: id, SKU: sku, SKUKey: normalize(sku),
					EAN: &ean, Name: line + " " + size, Category: category, Brand: sample.brand,
					Supplier: "Distribuidora " + sample.brand, Unit: "un", Active: (li+vi)%6 != 5, UpdatedAt: now,
				}
				if (li+vi)%6 != 5 {
					w, h, d := float64(58+vi*22), float64(115+vi*51), float64(54+vi*21)
					p.Width, p.Height, p.Depth = &w, &h, &d
				}
				products = append(products, p)
			}
		}
	}
	if err := tx.CreateInBatches(reversed(products), 200).Error; err != nil {
		return fmt.Errorf("produtos: %w", err)
	}

	fixtures := make([]fixtureRow, len(demoFixtures))
	for i, t := range demoFixtures {
		code := fmt.Sprintf("EQ-%03d", i+1)
		fixtures[i] = fixtureRow{
			ID: fmt.Sprintf("%s-equipamento-%d", id, i+1), CompanyID: id, Code: code, CodeKey: normalize(code),
			Name: t.name, Type: t.kind, Width: t.dims.Width, Height: t.dims.Height, Depth: t.dims.Depth,
			ShelfCount: t.shelves, Active: true, UpdatedAt: now,
		}
	}
	// Só o segundo modelo nasce com geometria configurada.
	revision := id + "-demo-geometry-1"
	fixtures[1].GeometryRevision = &revision
	fixtures[1].Modules = NewJSON(DefaultModules(fixtures[1].ID, demoFixtures[1].dims, demoFixtures[1].shelves))
	if err := tx.Create(reversed(fixtures)).Error; err != nil {
		return fmt.Errorf("equipamentos: %w", err)
	}

	var assortment []seedAssortment
	var allocations []seedStoreFixture
	for si, store := range stores {
		index := 0
		for pi, product := range products {
			if (pi+si)%4 == 0 {
				continue
			}
			assortment = append(assortment, seedAssortment{
				CompanyID: id, StoreID: store.ID, ProductID: product.ID,
				Stock:  (index*17 + si*13) % 180,
				Price:  math.Round((2.99+float64((index*73)%5700)/100)*100) / 100,
				Active: (index+si)%11 != 0,
			})
			index++
		}
		index = 0
		var storeAllocations []seedStoreFixture
		for fi, fixture := range fixtures {
			if (fi+si)%5 == 0 {
				continue
			}
			storeAllocations = append(storeAllocations, seedStoreFixture{
				ID: fmt.Sprintf("%s-eq-%d", store.ID, index+1), CompanyID: id, StoreID: store.ID, FixtureID: fixture.ID,
				Aisle: fmt.Sprintf("Corredor %d", index+1), Position: fmt.Sprintf("P-%02d", index+1),
				Active: true, Revision: 1, Category: tenantCategories[(si+index)%len(tenantCategories)],
			})
			index++
		}
		allocations = append(allocations, reversed(storeAllocations)...)
	}
	if err := tx.CreateInBatches(assortment, 500).Error; err != nil {
		return fmt.Errorf("sortimento: %w", err)
	}
	if err := tx.CreateInBatches(allocations, 500).Error; err != nil {
		return fmt.Errorf("alocações: %w", err)
	}

	// Planogramas da lista.
	planCount := 248
	if secondary {
		planCount = 56
	}
	statuses := []string{"published", "review", "draft", "executed"}
	type plan struct {
		row      planogramRow
		storeIDs []string
	}
	plans := make([]plan, planCount)
	for index := range plans {
		category := tenantCategories[index%len(tenantCategories)]
		var code string
		if secondary {
			code = fmt.Sprintf("AU-%03d", 100-index)
		} else {
			code = fmt.Sprintf("PL-%03d", 248-index+40)
		}
		status := statuses[index%len(statuses)]
		if index >= 9 && !secondary {
			switch {
			case index < 134:
				status = "published"
			case index < 157:
				status = "review"
			case index < 204:
				status = "draft"
			default:
				status = "executed"
			}
		}
		name := fmt.Sprintf("%s – %s", category, []string{"Exposição padrão", "Sortimento local", "Ponta de gôndola"}[index%3])
		if index < 9 && !secondary {
			name = demoHighlights[index]
		}
		hours := 5
		if index < 2 {
			hours = index + 3
		}
		var storeIDs []string
		for si, store := range stores {
			if (si+index)%(3+index%3) == 0 {
				storeIDs = append(storeIDs, store.ID)
			}
		}
		plans[index] = plan{
			row: planogramRow{
				ID: fmt.Sprintf("%s-pl-%d", id, index+1), CompanyID: id, Code: code, Name: name,
				Category: category, Owner: owners[index%len(owners)], Version: 1 + index%4,
				Status: status, UpdatedAt: date(index/2, hours),
			},
			storeIDs: storeIDs,
		}
	}

	// Publicações dos planogramas publicados ou executados.
	activeLimit := 36
	if secondary {
		activeLimit = 11
	}
	var publications []publicationRow
	for _, p := range plans {
		if p.row.Status != "published" && p.row.Status != "executed" {
			continue
		}
		index := len(publications)
		rate, status := 100.0, "closed"
		if index < activeLimit {
			rate, status = float64(20+(index*13)%74), "active"
		}
		publications = append(publications, publicationRow{
			ID: fmt.Sprintf("%s-pub-%d", id, index+1), CompanyID: id, PlanogramID: p.row.ID,
			Planogram: p.row.Name, Version: p.row.Version, Owner: p.row.Owner, StoreIDs: NewJSON(nonNil(p.storeIDs)),
			PublishedAt: p.row.UpdatedAt, DueAt: date(index/3-12, 0), ExecutionRate: rate, Status: status,
		})
	}

	// Notificações (antes de incluir os planogramas com documento, como no mock).
	target := func(s string) *string { return &s }
	notifications := []notificationRow{
		{ID: id + "-n-1", Kind: "published", Title: "Planograma publicado", Description: plans[0].row.Name, CreatedAt: date(0, 1), Target: target("/planogramas/" + plans[0].row.ID)},
		{ID: id + "-n-2", Kind: "approved", Title: "Planograma aprovado", Description: plans[1].row.Name, CreatedAt: date(0, 3), Target: target("/planogramas/" + plans[1].row.ID)},
		{ID: id + "-n-3", Kind: "imported", Title: "Importação concluída", Description: "Atualização do catálogo de produtos", CreatedAt: date(0, 5), Read: true},
		{ID: id + "-n-4", Kind: "executed", Title: "Execução finalizada", Description: stores[0].Name, CreatedAt: date(1, 0), Target: target("/publicacoes"), Read: true},
		{ID: id + "-n-5", Kind: "review", Title: "Revisão solicitada", Description: plans[3].row.Name, CreatedAt: date(2, 0), Target: target("/planogramas/" + plans[3].row.ID), Read: true},
	}
	for i := range notifications {
		notifications[i].CompanyID = id
	}

	// Planogramas com documento: modelo de referência (aprovado) e rascunho.
	firstWithDimensions := func(category string) *productRow {
		for i := range products {
			if products[i].Category == category && products[i].Active && products[i].Width != nil {
				return &products[i]
			}
		}
		return nil
	}
	var documented []plan
	if product := firstWithDimensions(tenantCategories[0]); product != nil {
		referenceID := id + "-planograma-referencia"
		fixture := fixtures[1]
		fixtureDims := Dimensions{fixture.Width, fixture.Height, fixture.Depth}
		modules := DefaultModules(fixture.ID, fixtureDims, fixture.ShelfCount)
		doc := demoDocument(stores[1].ID, referenceID+"-1", fixtureDims, modules, referenceID+"-exposicao", *product)
		documented = append(documented, plan{
			row: planogramRow{
				ID: referenceID, CompanyID: id, Code: "PL-REF-01", Name: tenantCategories[0] + " – Modelo de referência",
				Category: tenantCategories[0], Owner: owners[0], Version: 1, Status: "approved",
				Document: NewJSON(doc), UpdatedAt: date(1, 0),
			},
			storeIDs: []string{stores[1].ID},
		})
		if example := firstWithDimensions(tenantCategories[1]); example != nil {
			exampleID := id + "-planograma-edicao"
			dims := Dimensions{1300, 1800, 450}
			exampleModules := DefaultModules(exampleID, dims, 5)
			exampleDoc := demoDocument(stores[0].ID, exampleID, dims, exampleModules, exampleID+"-exposicao", *example)
			documented = append(documented, plan{
				row: planogramRow{
					ID: exampleID, CompanyID: id, Code: "PL-EDIT-01", Name: tenantCategories[1] + " – Rascunho de demonstração",
					Category: tenantCategories[1], Owner: owners[0], Version: 1, Status: "draft",
					Document: NewJSON(exampleDoc), UpdatedAt: date(1, 0),
				},
				storeIDs: []string{stores[0].ID},
			})
		}
	}

	// Ordem final do mock: [rascunho, referência, pl-1 … pl-N]. Em seq DESC, a
	// inserção vai de pl-N até o rascunho.
	ordered := append(reversed(plans), documented...)
	rows := make([]planogramRow, len(ordered))
	var links []seedPlanogramStore
	for i, p := range ordered {
		rows[i] = p.row
		for _, storeID := range p.storeIDs {
			links = append(links, seedPlanogramStore{PlanogramID: p.row.ID, StoreID: storeID})
		}
	}
	if err := tx.CreateInBatches(rows, 200).Error; err != nil {
		return fmt.Errorf("planogramas: %w", err)
	}
	if err := tx.CreateInBatches(links, 500).Error; err != nil {
		return fmt.Errorf("lojas dos planogramas: %w", err)
	}
	if len(publications) > 0 {
		if err := tx.CreateInBatches(reversed(publications), 200).Error; err != nil {
			return fmt.Errorf("publicações: %w", err)
		}
	}
	if err := tx.Create(reversed(notifications)).Error; err != nil {
		return fmt.Errorf("notificações: %w", err)
	}

	// Execuções por loja (storeExecutions do mock): a cada três publicações da
	// loja, uma ainda não começou.
	var executions []seedExecution
	for _, store := range stores {
		index := 0
		for _, pub := range publications {
			if pub.Status == "scheduled" || !contains(pub.StoreIDs.V, store.ID) {
				continue
			}
			rate := pub.ExecutionRate
			if rate != 100 && index%3 == 0 {
				rate = 0
			}
			status := "in_progress"
			var completed *time.Time
			switch rate {
			case 100:
				status = "done"
				at := pub.PublishedAt
				completed = &at
			case 0:
				status = "pending"
			}
			executions = append(executions, seedExecution{
				ID: pub.ID + "-" + store.ID, CompanyID: id, PublicationID: pub.ID, StoreID: store.ID,
				Status: status, ExecutionRate: rate, DueAt: pub.DueAt, CompletedAt: completed,
			})
			index++
		}
	}
	if len(executions) > 0 {
		if err := tx.CreateInBatches(executions, 500).Error; err != nil {
			return fmt.Errorf("execuções: %w", err)
		}
	}

	project := seedProject{
		ID: id + "-projeto-1", CompanyID: id, Name: "Revisão de exposição",
		Description: "Organização do sortimento e da exposição nas lojas de referência.",
		Objective:   "Revisar frentes e aproveitar o espaço nas prateleiras.",
		Category:    tenantCategories[0], StoreIDs: NewJSON([]string{stores[0].ID, stores[1].ID}),
		ClusterIDs: NewJSON([]string{}), Owners: NewJSON(owners[:1]), Priority: "normal",
		Status: "in_progress", Revision: 1, UpdatedAt: date(2, 0),
	}
	if err := tx.Create(&project).Error; err != nil {
		return fmt.Errorf("projeto: %w", err)
	}
	return nil
}

// demoDocument monta o DraftDocument com uma exposição na primeira prateleira.
func demoDocument(storeID, revision string, dims Dimensions, modules []FixtureModule, placementID string, product productRow) json.RawMessage {
	doc := map[string]any{
		"schemaVersion": 1,
		"units":         "mm",
		"revision":      1,
		"storeId":       storeID,
		"equipment": map[string]any{
			"name": "Estrutura do planograma",
			"geometry": map[string]any{
				"revision":   revision,
				"dimensions": dims,
				"modules":    modules,
			},
		},
		"placements": []map[string]any{{
			"id":        placementID,
			"productId": product.ID,
			"product": map[string]any{
				"name": product.Name, "sku": product.SKU,
				"dimensions": Dimensions{*product.Width, *product.Height, *product.Depth},
			},
			"shelfId":  modules[0].Shelves[0].ID,
			"rotation": 0,
			"x":        0,
			"facings":  2,
			"rows":     1,
			"stacks":   1,
		}},
	}
	data, _ := json.Marshal(doc)
	return data
}

func reversed[T any](items []T) []T {
	out := make([]T, len(items))
	for i, item := range items {
		out[len(items)-1-i] = item
	}
	return out
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
