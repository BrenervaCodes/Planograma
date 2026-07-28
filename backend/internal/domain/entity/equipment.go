package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Equipment e um equipamento (gondola, ilha, geladeira).
//
// **Nao tem store_id**: e um catalogo global, como esta hoje no front. Amarrar
// equipamento a loja e decisao de dominio ainda aberta (§2.1).
type Equipment struct {
	ID uuid.UUID `gorm:"column:id;primaryKey" json:"id"`

	Name          string `gorm:"column:name"           json:"name"`
	EquipmentType string `gorm:"column:equipment_type" json:"equipment_type"`

	Height  decimal.Decimal  `gorm:"column:height"   json:"height"`
	Width   decimal.Decimal  `gorm:"column:width"    json:"width"`
	DepthCM *decimal.Decimal `gorm:"column:depth_cm" json:"depth_cm,omitempty"`

	NumShelves int `gorm:"column:num_shelves" json:"num_shelves"`
	// ShelfHeights e NUMERIC[]. Aceita array e CSV na entrada; sai sempre array.
	ShelfHeights      DecimalArray     `gorm:"column:shelf_heights"        json:"shelf_heights,omitempty"`
	MaxWeightPerShelf *decimal.Decimal `gorm:"column:max_weight_per_shelf" json:"max_weight_per_shelf,omitempty"`

	Color    *string `gorm:"column:color"    json:"color,omitempty"`
	Aisle    *string `gorm:"column:aisle"    json:"aisle,omitempty"`
	Position *string `gorm:"column:position" json:"position,omitempty"`

	Status  string `gorm:"column:status"  json:"status"`
	Version int    `gorm:"column:version" json:"version"`

	CreatedBy *uuid.UUID `gorm:"column:created_by" json:"-"`
	UpdatedBy *uuid.UUID `gorm:"column:updated_by" json:"-"`

	CreatedAt time.Time  `gorm:"column:created_at" json:"created_date"`
	UpdatedAt time.Time  `gorm:"column:updated_at" json:"updated_date"`
	DeletedAt *time.Time `gorm:"column:deleted_at" json:"-"`
}

func (Equipment) TableName() string { return "equipment" }

// EquipmentSpec e a definicao CRUD de equipamentos.
var EquipmentSpec = Spec{
	Name:     "equipamento",
	NotFound: "equipamento nao encontrado",
	Table:    "equipment",

	Fields: map[string]Field{
		"name":                 {Column: "name", Kind: KindString, MaxLen: 160},
		"equipment_type":       {Column: "equipment_type", Kind: KindString, MaxLen: 60},
		"height":               {Column: "height", Kind: KindDecimal},
		"width":                {Column: "width", Kind: KindDecimal},
		"depth_cm":             {Column: "depth_cm", Kind: KindDecimal, Nullable: true},
		"num_shelves":          {Column: "num_shelves", Kind: KindInt},
		"shelf_heights":        {Column: "shelf_heights", Kind: KindDecimalArray, Nullable: true},
		"max_weight_per_shelf": {Column: "max_weight_per_shelf", Kind: KindDecimal, Nullable: true},
		"color":                {Column: "color", Kind: KindString, Nullable: true, MaxLen: 20},
		"aisle":                {Column: "aisle", Kind: KindString, Nullable: true, MaxLen: 40},
		"position":             {Column: "position", Kind: KindString, Nullable: true, MaxLen: 40},
		"status":               {Column: "status", Kind: KindString, MaxLen: 20},
	},
	Required: []string{"name", "equipment_type", "height", "width", "num_shelves"},

	Sortable: map[string]string{
		"created_date":   "created_at",
		"updated_date":   "updated_at",
		"name":           "name",
		"equipment_type": "equipment_type",
		"height":         "height",
		"width":          "width",
		"num_shelves":    "num_shelves",
		"aisle":          "aisle",
		"status":         "status",
	},
	DefaultOrder: "-created_date",

	Search:  []string{"name", "equipment_type", "aisle", "position"},
	Filters: map[string]string{"status": "status", "equipment_type": "equipment_type"},

	// Catalogo global: sem escopo por loja.
	ScopeColumn: "",

	Dependents: []Dependent{
		{Field: "planograms", Table: "planograms", Column: "equipment_id",
			Message: "%d planograma(s) usam este equipamento"},
	},
}
