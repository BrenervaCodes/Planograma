-- +goose Up
CREATE TABLE stores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(160) NOT NULL,
    erp_code VARCHAR(60),
    address TEXT, city VARCHAR(120), state VARCHAR(60),
    region VARCHAR(80), cluster VARCHAR(80), store_type VARCHAR(60),
    sales_area NUMERIC(10,2), num_aisles INTEGER,
    status VARCHAR(20) NOT NULL DEFAULT 'Ativa',
    version INTEGER NOT NULL DEFAULT 1,
    created_by UUID REFERENCES users(id), updated_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_stores_erp ON stores(erp_code)
    WHERE erp_code IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE equipment (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(160) NOT NULL,
    equipment_type VARCHAR(60) NOT NULL,
    height NUMERIC(8,2) NOT NULL,
    width  NUMERIC(8,2) NOT NULL,
    depth_cm NUMERIC(8,2),
    num_shelves INTEGER NOT NULL,
    shelf_heights NUMERIC(8,2)[],
    max_weight_per_shelf NUMERIC(8,2),
    color VARCHAR(20), aisle VARCHAR(40), position VARCHAR(40),
    status VARCHAR(20) NOT NULL DEFAULT 'Ativo',
    version INTEGER NOT NULL DEFAULT 1,
    created_by UUID REFERENCES users(id), updated_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);
-- store_id NAO entra: catalogo global, como esta hoje.

CREATE TABLE products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    erp_code VARCHAR(60), internal_code VARCHAR(60), barcode VARCHAR(40),
    description VARCHAR(300) NOT NULL,
    brand VARCHAR(120), category VARCHAR(120), subcategory VARCHAR(120),
    department VARCHAR(120), supplier VARCHAR(160),
    weight NUMERIC(10,3),
    height NUMERIC(8,2), width NUMERIC(8,2), depth NUMERIC(8,2), volume NUMERIC(10,3),
    dominant_color VARCHAR(20),
    photo_file_id UUID REFERENCES files(id) ON DELETE SET NULL,
    photo TEXT,
    packaging VARCHAR(80),
    min_facing INTEGER, max_facing INTEGER,
    min_stock INTEGER, max_stock INTEGER,
    price NUMERIC(12,2), cost NUMERIC(12,2), monthly_sales NUMERIC(12,2),
    status VARCHAR(20) NOT NULL DEFAULT 'Ativo',
    version INTEGER NOT NULL DEFAULT 1,
    created_by UUID REFERENCES users(id), updated_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_products_barcode ON products(barcode)
    WHERE barcode IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_products_category ON products(category) WHERE deleted_at IS NULL;
CREATE INDEX idx_products_status   ON products(status);

CREATE TABLE planograms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(200) NOT NULL,
    store_id     UUID NOT NULL REFERENCES stores(id)    ON DELETE RESTRICT,
    equipment_id UUID NOT NULL REFERENCES equipment(id) ON DELETE RESTRICT,
    category VARCHAR(120), scenario VARCHAR(60),
    status VARCHAR(20) NOT NULL DEFAULT 'Rascunho',
    layout_data JSONB NOT NULL DEFAULT '{}',
    total_products INTEGER NOT NULL DEFAULT 0,
    space_utilization NUMERIC(5,2),
    version INTEGER NOT NULL DEFAULT 1,
    created_by UUID REFERENCES users(id), updated_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_planograms_store  ON planograms(store_id);
CREATE INDEX idx_planograms_status ON planograms(status);

-- +goose Down
DROP TABLE planograms;
DROP TABLE products;
DROP TABLE equipment;
DROP TABLE stores;
