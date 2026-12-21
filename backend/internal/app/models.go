package app

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

// Tipos compartilhados entre os módulos: linhas do banco (sufixo Row) e as
// projeções do contrato (src/contracts/*.ts), com as mesmas chaves JSON.

// Dimensions em milímetros, na ordem largura, altura, profundidade.
type Dimensions struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Depth  float64 `json:"depth"`
}

// ---------------------------------------------------------------- lojas

type storeRow struct {
	ID        string
	CompanyID string
	Code      string
	CodeKey   string
	Name      string
	Banner    string
	Region    string
	City      string
	State     string
	Format    string
	SalesArea float64
	Owner     string
	Active    bool
	Notes     string
	Seq       int64 `gorm:"->"`
	UpdatedAt time.Time
}

func (storeRow) TableName() string { return "stores" }

// Store é o tipo Store do contrato.
type Store struct {
	ID         string   `json:"id"`
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	Banner     string   `json:"banner"`
	Region     string   `json:"region"`
	City       string   `json:"city"`
	State      string   `json:"state"`
	Format     string   `json:"format"`
	SalesArea  float64  `json:"salesArea"`
	Owner      string   `json:"owner"`
	Active     bool     `json:"active"`
	Notes      string   `json:"notes"`
	ClusterIDs []string `json:"clusterIds"`
}

func (r storeRow) store() Store {
	return Store{
		ID: r.ID, Code: r.Code, Name: r.Name, Banner: r.Banner, Region: r.Region, City: r.City,
		State: r.State, Format: r.Format, SalesArea: r.SalesArea, Owner: r.Owner, Active: r.Active,
		Notes: r.Notes, ClusterIDs: []string{},
	}
}

// storesWithClusters projeta as linhas e preenche clusterIds na ordem de
// vínculo.
func (a *API) storesWithClusters(ctx context.Context, rows []storeRow) ([]Store, error) {
	stores := make([]Store, len(rows))
	ids := make([]string, len(rows))
	index := make(map[string]int, len(rows))
	for i, row := range rows {
		stores[i] = row.store()
		ids[i] = row.ID
		index[row.ID] = i
	}
	if len(ids) == 0 {
		return stores, nil
	}
	var links []struct {
		StoreID   string
		ClusterID string
	}
	if err := a.db.WithContext(ctx).Raw(
		"SELECT store_id, cluster_id FROM store_clusters WHERE store_id IN ? ORDER BY seq", ids,
	).Scan(&links).Error; err != nil {
		return nil, internal("buscar clusters das lojas", err)
	}
	for _, link := range links {
		i := index[link.StoreID]
		stores[i].ClusterIDs = append(stores[i].ClusterIDs, link.ClusterID)
	}
	return stores, nil
}

// companyStores devolve todas as lojas da empresa, na ordem da lista.
func (a *API) companyStores(ctx context.Context, companyID string) ([]Store, error) {
	var rows []storeRow
	if err := a.db.WithContext(ctx).Where("company_id = ?", companyID).Order("seq DESC").Find(&rows).Error; err != nil {
		return nil, internal("listar lojas", err)
	}
	return a.storesWithClusters(ctx, rows)
}

// ---------------------------------------------------------------- categorias

type categoryRow struct {
	ID          string
	CompanyID   string
	Name        string
	NameKey     string
	Description string
	Active      bool
	Seq         int64 `gorm:"->"`
	UpdatedAt   time.Time
}

func (categoryRow) TableName() string { return "categories" }

// categoryByName busca a categoria pelo nome normalizado.
func (a *API) categoryByName(db *gorm.DB, companyID, name string) (*categoryRow, error) {
	var rows []categoryRow
	if err := db.Where("company_id = ? AND name_key = ?", companyID, normalize(name)).Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar categoria", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// allowsCategory reproduz a regra do mock: a categoria precisa existir e estar
// ativa, salvo quando é a categoria que o registro já usa.
func allowsCategory(category *categoryRow, currentName string) bool {
	return category != nil && (category.Active || (currentName != "" && category.Name == currentName))
}

// ---------------------------------------------------------------- produtos

type productRow struct {
	ID        string
	CompanyID string
	SKU       string  `gorm:"column:sku"`
	SKUKey    string  `gorm:"column:sku_key"`
	EAN       *string `gorm:"column:ean"`
	Name      string
	Category  string
	Brand     string
	Supplier  string
	Unit      string
	Width     *float64
	Height    *float64
	Depth     *float64
	ImageID   *string
	Active    bool
	Seq       int64 `gorm:"->"`
	UpdatedAt time.Time
}

func (productRow) TableName() string { return "products" }

// Product é o tipo Product do contrato.
type Product struct {
	ID         string      `json:"id"`
	SKU        string      `json:"sku"`
	EAN        *string     `json:"ean"`
	Name       string      `json:"name"`
	Category   string      `json:"category"`
	Brand      string      `json:"brand"`
	Supplier   string      `json:"supplier"`
	Unit       string      `json:"unit"`
	Dimensions *Dimensions `json:"dimensions"`
	ImageID    *string     `json:"imageId"`
	Active     bool        `json:"active"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

func (r productRow) product() Product {
	p := Product{
		ID: r.ID, SKU: r.SKU, EAN: r.EAN, Name: r.Name, Category: r.Category, Brand: r.Brand,
		Supplier: r.Supplier, Unit: r.Unit, ImageID: r.ImageID, Active: r.Active, UpdatedAt: r.UpdatedAt,
	}
	if r.Width != nil && r.Height != nil && r.Depth != nil {
		p.Dimensions = &Dimensions{Width: *r.Width, Height: *r.Height, Depth: *r.Depth}
	}
	return p
}

// ---------------------------------------------------------------- equipamentos

// FixtureShelf e FixtureModule seguem src/contracts/fixture-geometry.ts.
type FixtureShelf struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	X          float64  `json:"x"`
	Elevation  float64  `json:"elevation"`
	Width      float64  `json:"width"`
	Depth      float64  `json:"depth"`
	Thickness  float64  `json:"thickness"`
	CapacityKg *float64 `json:"capacityKg"`
}

type FixtureModule struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	X       float64        `json:"x"`
	Width   float64        `json:"width"`
	Height  float64        `json:"height"`
	Depth   float64        `json:"depth"`
	Shelves []FixtureShelf `json:"shelves"`
}

type fixtureRow struct {
	ID               string
	CompanyID        string
	Code             string
	CodeKey          string
	Name             string
	Type             string
	Width            float64
	Height           float64
	Depth            float64
	ShelfCount       int
	Active           bool
	GeometryRevision *string
	Modules          JSON[[]FixtureModule]
	Seq              int64 `gorm:"->"`
	UpdatedAt        time.Time
}

func (fixtureRow) TableName() string { return "fixtures" }

// Fixture é o tipo Fixture do contrato.
type Fixture struct {
	ID                 string     `json:"id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	Type               string     `json:"type"`
	Dimensions         Dimensions `json:"dimensions"`
	ShelfCount         int        `json:"shelfCount"`
	Active             bool       `json:"active"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	GeometryConfigured bool       `json:"geometryConfigured,omitempty"`
}

func (r fixtureRow) fixture() Fixture {
	return Fixture{
		ID: r.ID, Code: r.Code, Name: r.Name, Type: r.Type,
		Dimensions: Dimensions{Width: r.Width, Height: r.Height, Depth: r.Depth},
		ShelfCount: r.ShelfCount, Active: r.Active, UpdatedAt: r.UpdatedAt,
		GeometryConfigured: r.Modules.V != nil,
	}
}

// ---------------------------------------------------------------- planogramas

// LatestApproval é o resumo da última solicitação de aprovação.
type LatestApproval struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Comment string `json:"comment"`
}

type planogramRow struct {
	ID             string
	CompanyID      string
	Code           string
	Name           string
	Category       string
	Owner          string
	Version        int
	Status         string
	ProjectID      *string
	Document       JSON[json.RawMessage]
	LatestApproval JSON[*LatestApproval]
	Seq            int64 `gorm:"->"`
	UpdatedAt      time.Time
}

func (planogramRow) TableName() string { return "planograms" }

// Planogram é o tipo Planogram do contrato (resumo de lista e detalhe).
type Planogram struct {
	ID             string          `json:"id"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Category       string          `json:"category"`
	Owner          string          `json:"owner"`
	Version        int             `json:"version"`
	Status         string          `json:"status"`
	StoreIDs       []string        `json:"storeIds"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	ProjectID      *string         `json:"projectId,omitempty"`
	HasDocument    bool            `json:"hasDocument,omitempty"`
	LatestApproval *LatestApproval `json:"latestApproval,omitempty"`
}

func (r planogramRow) planogram(storeIDs []string) Planogram {
	if storeIDs == nil {
		storeIDs = []string{}
	}
	return Planogram{
		ID: r.ID, Code: r.Code, Name: r.Name, Category: r.Category, Owner: r.Owner,
		Version: r.Version, Status: r.Status, StoreIDs: storeIDs, UpdatedAt: r.UpdatedAt,
		ProjectID: r.ProjectID, HasDocument: len(r.Document.V) > 0, LatestApproval: r.LatestApproval.V,
	}
}

// planogramsWithStores projeta as linhas com storeIds.
func (a *API) planogramsWithStores(ctx context.Context, rows []planogramRow) ([]Planogram, error) {
	out := make([]Planogram, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	links, err := a.planogramStoreIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		out[i] = row.planogram(links[row.ID])
	}
	return out, nil
}

func (a *API) planogramStoreIDs(ctx context.Context, ids []string) (map[string][]string, error) {
	var links []struct {
		PlanogramID string
		StoreID     string
	}
	if err := a.db.WithContext(ctx).Raw(
		"SELECT planogram_id, store_id FROM planogram_stores WHERE planogram_id IN ? ORDER BY seq", ids,
	).Scan(&links).Error; err != nil {
		return nil, internal("buscar lojas dos planogramas", err)
	}
	out := make(map[string][]string, len(ids))
	for _, link := range links {
		out[link.PlanogramID] = append(out[link.PlanogramID], link.StoreID)
	}
	return out, nil
}

// ---------------------------------------------------------------- publicações e atividade

type publicationRow struct {
	ID            string
	CompanyID     string
	PlanogramID   string
	Planogram     string
	Version       int
	Owner         string
	StoreIDs      JSON[[]string] `gorm:"column:store_ids"`
	PublishedAt   time.Time
	DueAt         time.Time
	ExecutionRate float64
	Status        string
	Seq           int64 `gorm:"->"`
}

func (publicationRow) TableName() string { return "publications" }

// Publication é o tipo Publication do contrato.
type Publication struct {
	ID            string    `json:"id"`
	PlanogramID   string    `json:"planogramId"`
	Planogram     string    `json:"planogram"`
	Version       int       `json:"version"`
	Owner         string    `json:"owner"`
	StoreIDs      []string  `json:"storeIds"`
	PublishedAt   time.Time `json:"publishedAt"`
	DueAt         time.Time `json:"dueAt"`
	ExecutionRate float64   `json:"executionRate"`
	Status        string    `json:"status"`
}

func (r publicationRow) publication() Publication {
	ids := r.StoreIDs.V
	if ids == nil {
		ids = []string{}
	}
	return Publication{
		ID: r.ID, PlanogramID: r.PlanogramID, Planogram: r.Planogram, Version: r.Version,
		Owner: r.Owner, StoreIDs: ids, PublishedAt: r.PublishedAt, DueAt: r.DueAt,
		ExecutionRate: r.ExecutionRate, Status: r.Status,
	}
}

type notificationRow struct {
	ID          string    `json:"id"`
	CompanyID   string    `json:"-"`
	Kind        string    `json:"kind"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Target      *string   `json:"target,omitempty"`
	Read        bool      `json:"read"`
	CreatedAt   time.Time `json:"createdAt"`
	Seq         int64     `json:"-" gorm:"->"`
}

func (notificationRow) TableName() string { return "notifications" }

// notify registra uma atividade da empresa (aparece no sino e no painel).
func (a *API) notify(db *gorm.DB, companyID, kind, title, description string, target *string) error {
	return db.Create(&notificationRow{
		ID: newID(), CompanyID: companyID, Kind: kind, Title: title, Description: description,
		Target: target, CreatedAt: a.now(),
	}).Error
}
