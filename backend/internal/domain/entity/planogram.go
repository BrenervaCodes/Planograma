package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Planogram e a montagem de produtos num equipamento, dentro de uma loja.
//
// **Nao tem `deleted_at`** (§6.3): diferente das outras tres entidades, o DELETE de
// planograma e definitivo. Isso esta declarado no Spec via HardDelete.
type Planogram struct {
	ID uuid.UUID `gorm:"column:id;primaryKey" json:"id"`

	Name        string    `gorm:"column:name"         json:"name"`
	StoreID     uuid.UUID `gorm:"column:store_id"     json:"store_id"`
	EquipmentID uuid.UUID `gorm:"column:equipment_id" json:"equipment_id"`

	Category *string `gorm:"column:category" json:"category,omitempty"`
	Scenario *string `gorm:"column:scenario" json:"scenario,omitempty"`
	Status   string  `gorm:"column:status"   json:"status"`

	// LayoutData sai como **objeto** na resposta, decisao confirmada com o Matheus.
	// A entrada aceita objeto e string com json (o que o front manda hoje).
	LayoutData JSONObject `gorm:"column:layout_data" json:"layout_data"`

	// TotalProducts e SpaceUtilization sao gravados como o front manda — o servidor
	// **nao** recalcula nesta fase (§F6).
	TotalProducts    int              `gorm:"column:total_products"    json:"total_products"`
	SpaceUtilization *decimal.Decimal `gorm:"column:space_utilization" json:"space_utilization,omitempty"`

	Version int `gorm:"column:version" json:"version"`

	CreatedBy *uuid.UUID `gorm:"column:created_by" json:"-"`
	UpdatedBy *uuid.UUID `gorm:"column:updated_by" json:"-"`

	CreatedAt time.Time `gorm:"column:created_at" json:"created_date"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_date"`
}

func (Planogram) TableName() string { return "planograms" }

// PlanogramSpec e a definicao CRUD de planogramas.
var PlanogramSpec = Spec{
	Name:     "planograma",
	NotFound: "planograma nao encontrado",
	Table:    "planograms",

	Fields: map[string]Field{
		"name":              {Column: "name", Kind: KindString, MaxLen: 200},
		"store_id":          {Column: "store_id", Kind: KindUUID},
		"equipment_id":      {Column: "equipment_id", Kind: KindUUID},
		"category":          {Column: "category", Kind: KindString, Nullable: true, MaxLen: 120},
		"scenario":          {Column: "scenario", Kind: KindString, Nullable: true, MaxLen: 60},
		"status":            {Column: "status", Kind: KindString, MaxLen: 20},
		"layout_data":       {Column: "layout_data", Kind: KindJSON},
		"total_products":    {Column: "total_products", Kind: KindInt},
		"space_utilization": {Column: "space_utilization", Kind: KindDecimal, Nullable: true},
	},
	Required: []string{"name", "store_id", "equipment_id"},

	Sortable: map[string]string{
		"created_date":      "created_at",
		"updated_date":      "updated_at",
		"name":              "name",
		"category":          "category",
		"scenario":          "scenario",
		"status":            "status",
		"total_products":    "total_products",
		"space_utilization": "space_utilization",
	},
	DefaultOrder: "-created_date",

	Search: []string{"name", "category", "scenario"},
	// store_id na listagem: a tela navega loja -> planogramas.
	Filters: map[string]string{
		"status":       "status",
		"category":     "category",
		"scenario":     "scenario",
		"store_id":     "store_id",
		"equipment_id": "equipment_id",
	},

	// Escopado por loja: quem tem scope_all_stores = false so alcanca os
	// planogramas das lojas do proprio vinculo.
	ScopeColumn: "store_id",

	// A tabela nao tem deleted_at: o DELETE remove a linha.
	HardDelete: true,

	// Nada depende de planograma.
	Dependents: nil,
}

// PlanogramLayoutLimits sao os limites de shape do layout_data.
//
// Validacao **minima** de propósito: `bays` e a lista de prateleiras. Regra fisica
// (transbordo, peso, facing, empilhamento) fica fora de escopo (§10) — sao decisoes
// de dominio ainda abertas.
const (
	MinBays = 1
	MaxBays = 6
)
