package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Store e uma loja.
//
// Sobre as tags:
//
//   - `gorm:"column:..."` e a coluna real; `json:"..."` e o nome no contrato da
//     API. Sao diferentes so nos timestamps, que o front consome como
//     `created_date` / `updated_date`.
//   - todo campo opcional e ponteiro com `omitempty`. Isso e **compatibilidade**,
//     nao estilo: as telas fazem `{...emptyStore, ...store}`, e um `null` no JSON
//     sobrescreveria a string vazia do form, virando `<input value={null}>`.
//     Omitindo a chave, o valor do form sobrevive.
type Store struct {
	ID uuid.UUID `gorm:"column:id;primaryKey" json:"id"`

	Name      string  `gorm:"column:name"       json:"name"`
	ERPCode   *string `gorm:"column:erp_code"   json:"erp_code,omitempty"`
	Address   *string `gorm:"column:address"    json:"address,omitempty"`
	City      *string `gorm:"column:city"       json:"city,omitempty"`
	State     *string `gorm:"column:state"      json:"state,omitempty"`
	Region    *string `gorm:"column:region"     json:"region,omitempty"`
	Cluster   *string `gorm:"column:cluster"    json:"cluster,omitempty"`
	StoreType *string `gorm:"column:store_type" json:"store_type,omitempty"`

	SalesArea *decimal.Decimal `gorm:"column:sales_area" json:"sales_area,omitempty"`
	NumAisles *int             `gorm:"column:num_aisles" json:"num_aisles,omitempty"`

	Status  string `gorm:"column:status"  json:"status"`
	Version int    `gorm:"column:version" json:"version"`

	CreatedBy *uuid.UUID `gorm:"column:created_by" json:"-"`
	UpdatedBy *uuid.UUID `gorm:"column:updated_by" json:"-"`

	CreatedAt time.Time  `gorm:"column:created_at" json:"created_date"`
	UpdatedAt time.Time  `gorm:"column:updated_at" json:"updated_date"`
	DeletedAt *time.Time `gorm:"column:deleted_at" json:"-"`
}

func (Store) TableName() string { return "stores" }

// StoreSpec e a definicao CRUD de lojas.
var StoreSpec = Spec{
	Name:     "loja",
	NotFound: "loja nao encontrada",
	Table:    "stores",

	Fields: map[string]Field{
		"name":       {Column: "name", Kind: KindString, MaxLen: 160},
		"erp_code":   {Column: "erp_code", Kind: KindString, Nullable: true, MaxLen: 60},
		"address":    {Column: "address", Kind: KindString, Nullable: true},
		"city":       {Column: "city", Kind: KindString, Nullable: true, MaxLen: 120},
		"state":      {Column: "state", Kind: KindString, Nullable: true, MaxLen: 60},
		"region":     {Column: "region", Kind: KindString, Nullable: true, MaxLen: 80},
		"cluster":    {Column: "cluster", Kind: KindString, Nullable: true, MaxLen: 80},
		"store_type": {Column: "store_type", Kind: KindString, Nullable: true, MaxLen: 60},
		"sales_area": {Column: "sales_area", Kind: KindDecimal, Nullable: true},
		"num_aisles": {Column: "num_aisles", Kind: KindInt, Nullable: true},
		"status":     {Column: "status", Kind: KindString, MaxLen: 20},
	},
	Required: []string{"name"},

	Sortable: map[string]string{
		"created_date": "created_at",
		"updated_date": "updated_at",
		"name":         "name",
		"erp_code":     "erp_code",
		"city":         "city",
		"region":       "region",
		"cluster":      "cluster",
		"sales_area":   "sales_area",
		"num_aisles":   "num_aisles",
		"status":       "status",
	},
	DefaultOrder: "-created_date",

	Search:  []string{"name", "erp_code", "address", "city", "state", "region", "cluster", "store_type"},
	Filters: map[string]string{"status": "status", "city": "city", "region": "region"},

	// A loja e o recurso escopado: quem tem scope_all_stores = false so alcanca as
	// lojas do proprio vinculo.
	ScopeColumn: "id",

	Dependents: []Dependent{
		{Field: "planograms", Table: "planograms", Column: "store_id",
			Message: "%d planograma(s) usam esta loja"},
		{Field: "user_stores", Table: "user_stores", Column: "store_id",
			Message: "%d usuario(s) tem escopo nesta loja"},
	},
}
