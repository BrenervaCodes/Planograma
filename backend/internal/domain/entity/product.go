package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Product e um produto do catalogo. Global, sem escopo por loja.
type Product struct {
	ID uuid.UUID `gorm:"column:id;primaryKey" json:"id"`

	ERPCode      *string `gorm:"column:erp_code"      json:"erp_code,omitempty"`
	InternalCode *string `gorm:"column:internal_code" json:"internal_code,omitempty"`
	Barcode      *string `gorm:"column:barcode"       json:"barcode,omitempty"`

	Description string  `gorm:"column:description" json:"description"`
	Brand       *string `gorm:"column:brand"       json:"brand,omitempty"`
	Category    *string `gorm:"column:category"    json:"category,omitempty"`
	Subcategory *string `gorm:"column:subcategory" json:"subcategory,omitempty"`
	Department  *string `gorm:"column:department"  json:"department,omitempty"`
	Supplier    *string `gorm:"column:supplier"    json:"supplier,omitempty"`

	Weight *decimal.Decimal `gorm:"column:weight" json:"weight,omitempty"`
	Height *decimal.Decimal `gorm:"column:height" json:"height,omitempty"`
	Width  *decimal.Decimal `gorm:"column:width"  json:"width,omitempty"`
	Depth  *decimal.Decimal `gorm:"column:depth"  json:"depth,omitempty"`
	Volume *decimal.Decimal `gorm:"column:volume" json:"volume,omitempty"`

	DominantColor *string `gorm:"column:dominant_color" json:"dominant_color,omitempty"`

	// PhotoFileID passa a ser preenchido na F5, quando o upload existir. Hoje nao e
	// gravavel pela API.
	PhotoFileID *uuid.UUID `gorm:"column:photo_file_id" json:"photo_file_id,omitempty"`
	// Photo e a URL da imagem, que o front joga direto no <img src>.
	Photo     *string `gorm:"column:photo"     json:"photo,omitempty"`
	Packaging *string `gorm:"column:packaging" json:"packaging,omitempty"`

	MinFacing *int `gorm:"column:min_facing" json:"min_facing,omitempty"`
	MaxFacing *int `gorm:"column:max_facing" json:"max_facing,omitempty"`
	MinStock  *int `gorm:"column:min_stock"  json:"min_stock,omitempty"`
	MaxStock  *int `gorm:"column:max_stock"  json:"max_stock,omitempty"`

	Price        *decimal.Decimal `gorm:"column:price"         json:"price,omitempty"`
	Cost         *decimal.Decimal `gorm:"column:cost"          json:"cost,omitempty"`
	MonthlySales *decimal.Decimal `gorm:"column:monthly_sales" json:"monthly_sales,omitempty"`

	Status  string `gorm:"column:status"  json:"status"`
	Version int    `gorm:"column:version" json:"version"`

	CreatedBy *uuid.UUID `gorm:"column:created_by" json:"-"`
	UpdatedBy *uuid.UUID `gorm:"column:updated_by" json:"-"`

	CreatedAt time.Time  `gorm:"column:created_at" json:"created_date"`
	UpdatedAt time.Time  `gorm:"column:updated_at" json:"updated_date"`
	DeletedAt *time.Time `gorm:"column:deleted_at" json:"-"`
}

func (Product) TableName() string { return "products" }

// ProductSpec e a definicao CRUD de produtos.
var ProductSpec = Spec{
	Name:     "produto",
	NotFound: "produto nao encontrado",
	Table:    "products",

	Fields: map[string]Field{
		"erp_code":       {Column: "erp_code", Kind: KindString, Nullable: true, MaxLen: 60},
		"internal_code":  {Column: "internal_code", Kind: KindString, Nullable: true, MaxLen: 60},
		"barcode":        {Column: "barcode", Kind: KindString, Nullable: true, MaxLen: 40},
		"description":    {Column: "description", Kind: KindString, MaxLen: 300},
		"brand":          {Column: "brand", Kind: KindString, Nullable: true, MaxLen: 120},
		"category":       {Column: "category", Kind: KindString, Nullable: true, MaxLen: 120},
		"subcategory":    {Column: "subcategory", Kind: KindString, Nullable: true, MaxLen: 120},
		"department":     {Column: "department", Kind: KindString, Nullable: true, MaxLen: 120},
		"supplier":       {Column: "supplier", Kind: KindString, Nullable: true, MaxLen: 160},
		"weight":         {Column: "weight", Kind: KindDecimal, Nullable: true},
		"height":         {Column: "height", Kind: KindDecimal, Nullable: true},
		"width":          {Column: "width", Kind: KindDecimal, Nullable: true},
		"depth":          {Column: "depth", Kind: KindDecimal, Nullable: true},
		"volume":         {Column: "volume", Kind: KindDecimal, Nullable: true},
		"dominant_color": {Column: "dominant_color", Kind: KindString, Nullable: true, MaxLen: 20},
		"photo":          {Column: "photo", Kind: KindString, Nullable: true},
		"packaging":      {Column: "packaging", Kind: KindString, Nullable: true, MaxLen: 80},
		"min_facing":     {Column: "min_facing", Kind: KindInt, Nullable: true},
		"max_facing":     {Column: "max_facing", Kind: KindInt, Nullable: true},
		"min_stock":      {Column: "min_stock", Kind: KindInt, Nullable: true},
		"max_stock":      {Column: "max_stock", Kind: KindInt, Nullable: true},
		"price":          {Column: "price", Kind: KindDecimal, Nullable: true},
		"cost":           {Column: "cost", Kind: KindDecimal, Nullable: true},
		"monthly_sales":  {Column: "monthly_sales", Kind: KindDecimal, Nullable: true},
		"status":         {Column: "status", Kind: KindString, MaxLen: 20},
	},
	Required: []string{"description"},

	Sortable: map[string]string{
		"created_date":  "created_at",
		"updated_date":  "updated_at",
		"description":   "description",
		"erp_code":      "erp_code",
		"barcode":       "barcode",
		"brand":         "brand",
		"category":      "category",
		"department":    "department",
		"supplier":      "supplier",
		"price":         "price",
		"cost":          "cost",
		"monthly_sales": "monthly_sales",
		"weight":        "weight",
		"status":        "status",
	},
	DefaultOrder: "-created_date",

	Search: []string{
		"description", "erp_code", "internal_code", "barcode",
		"brand", "category", "subcategory", "department", "supplier",
	},
	Filters: map[string]string{
		"status":      "status",
		"category":    "category",
		"subcategory": "subcategory",
		"brand":       "brand",
		"department":  "department",
	},

	// Catalogo global: sem escopo por loja.
	ScopeColumn: "",

	// Produto nao tem dependente por FK. Planograma referencia produto **dentro** do
	// layout_data (JSONB), sem chave estrangeira — e como o soft delete mantem a
	// linha, a referencia continua resolvendo. Varrer o JSONB de todos os
	// planogramas a cada DELETE seria caro e nao ganharia integridade.
	Dependents: nil,
}
