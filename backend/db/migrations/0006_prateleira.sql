-- +goose Up
-- Esquema da Prateleira: o frontend React/TypeScript trabalha com várias empresas
-- e contratos em docs/openapi.yaml. O domínio da versão anterior (stores,
-- equipment, products, planograms, files e user_stores) atendia o frontend
-- antigo, que não existe mais, e é substituído aqui. Ver DECISIONS.md (F10).
CREATE EXTENSION IF NOT EXISTS unaccent;

DROP TABLE IF EXISTS user_stores, planograms, products, equipment, stores, files CASCADE;

ALTER TABLE users DROP CONSTRAINT chk_users_role;
ALTER TABLE users DROP CONSTRAINT chk_users_status;
ALTER TABLE users DROP COLUMN role, DROP COLUMN scope_all_stores;
ALTER TABLE users ADD CONSTRAINT chk_users_status CHECK (status IN ('active','disabled','locked'));
ALTER TABLE users ADD COLUMN email_verified_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN mfa_secret TEXT;
UPDATE users SET email_verified_at = created_at;

CREATE TABLE companies (
    id         TEXT PRIMARY KEY,
    name       VARCHAR(120) NOT NULL,
    initials   VARCHAR(4) NOT NULL,
    -- Responsáveis oferecidos nos cadastros (lojas, planogramas, projetos).
    owners     JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Vínculo do usuário com a empresa. As permissões ficam gravadas por vínculo: o
-- papel define o preset na criação, e o servidor confere a lista em toda rota.
CREATE TABLE memberships (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id  TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    role        VARCHAR(30) NOT NULL,
    permissions JSONB NOT NULL DEFAULT '[]',
    position    INTEGER NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, company_id)
);

ALTER TABLE sessions ADD COLUMN active_company_id TEXT REFERENCES companies(id) ON DELETE SET NULL;

-- Desafios de autenticação: MFA pendente, redefinição de senha, verificação de
-- e-mail, primeiro acesso e convite. Só o hash do token é gravado.
CREATE TABLE auth_challenges (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose    VARCHAR(20) NOT NULL,
    token_hash CHAR(64) NOT NULL UNIQUE,
    attempts   INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_auth_challenges_purpose CHECK (purpose IN
        ('mfa','reset-password','verify-email','first-access','accept-invite'))
);
CREATE INDEX idx_auth_challenges_user ON auth_challenges(user_id);

-- Convenções das tabelas de domínio:
--   * id TEXT: IDs opacos. O seed usa os mesmos IDs da demonstração
--     (ex.: horizonte-loja-1); registros novos recebem UUID.
--   * company_id em toda tabela: todo acesso filtra pela empresa ativa.
--   * *_key: forma normalizada (sem acento, minúscula) usada na unicidade.
--   * seq: ordem de inserção. As listas saem em seq DESC (mais recente primeiro),
--     como a demonstração, que insere registros novos no início da lista.

CREATE TABLE stores (
    id         TEXT PRIMARY KEY,
    company_id TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code       VARCHAR(30) NOT NULL,
    code_key   VARCHAR(30) NOT NULL,
    name       VARCHAR(120) NOT NULL,
    banner     VARCHAR(120) NOT NULL,
    region     VARCHAR(120) NOT NULL,
    city       VARCHAR(120) NOT NULL,
    state      CHAR(2) NOT NULL,
    format     VARCHAR(120) NOT NULL,
    sales_area NUMERIC(12,2) NOT NULL,
    owner      VARCHAR(120) NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    notes      VARCHAR(500) NOT NULL DEFAULT '',
    seq        BIGSERIAL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code_key)
);
CREATE INDEX idx_stores_company ON stores(company_id, seq DESC);

CREATE TABLE clusters (
    id          TEXT PRIMARY KEY,
    company_id  TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name        VARCHAR(100) NOT NULL,
    name_key    VARCHAR(100) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    basis       VARCHAR(20) NOT NULL,
    revision    INTEGER NOT NULL DEFAULT 1,
    seq         BIGSERIAL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, name_key)
);

CREATE TABLE store_clusters (
    store_id   TEXT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    cluster_id TEXT NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,
    seq        BIGSERIAL,
    PRIMARY KEY (store_id, cluster_id)
);
CREATE INDEX idx_store_clusters_cluster ON store_clusters(cluster_id);

CREATE TABLE categories (
    id          TEXT PRIMARY KEY,
    company_id  TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name        VARCHAR(120) NOT NULL,
    name_key    VARCHAR(120) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    seq         BIGSERIAL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, name_key)
);

CREATE TABLE images (
    id          TEXT PRIMARY KEY,
    company_id  TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name        VARCHAR(120) NOT NULL,
    alt_text    VARCHAR(250) NOT NULL DEFAULT '',
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    file_name   VARCHAR(255) NOT NULL,
    mime_type   VARCHAR(20) NOT NULL,
    size        BIGINT NOT NULL,
    storage_key TEXT NOT NULL,
    checksum    CHAR(64) NOT NULL,
    seq         BIGSERIAL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_images_company ON images(company_id, seq DESC);

-- O nome da categoria é gravado no produto (o contrato usa o nome). Renomear a
-- categoria atualiza as referências na mesma transação.
CREATE TABLE products (
    id         TEXT PRIMARY KEY,
    company_id TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    sku        VARCHAR(40) NOT NULL,
    sku_key    VARCHAR(40) NOT NULL,
    ean        VARCHAR(14),
    name       VARCHAR(120) NOT NULL,
    category   VARCHAR(120) NOT NULL,
    brand      VARCHAR(120) NOT NULL,
    supplier   VARCHAR(120) NOT NULL,
    unit       VARCHAR(2) NOT NULL DEFAULT 'un',
    width      NUMERIC(12,2),
    height     NUMERIC(12,2),
    depth      NUMERIC(12,2),
    -- Imagem frontal. As demais posições ficam em product_image_links.
    image_id   TEXT REFERENCES images(id),
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    seq        BIGSERIAL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, sku_key),
    CONSTRAINT chk_products_unit CHECK (unit IN ('un','kg','l')),
    CONSTRAINT chk_products_dimensions CHECK (
        (width IS NULL AND height IS NULL AND depth IS NULL) OR
        (width IS NOT NULL AND height IS NOT NULL AND depth IS NOT NULL))
);
CREATE UNIQUE INDEX uq_products_ean ON products(company_id, ean) WHERE ean IS NOT NULL;
CREATE INDEX idx_products_company ON products(company_id, seq DESC);

CREATE TABLE product_image_links (
    product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    position   VARCHAR(5) NOT NULL,
    image_id   TEXT NOT NULL REFERENCES images(id),
    PRIMARY KEY (product_id, position),
    CONSTRAINT chk_product_image_links_position CHECK (position IN ('side','top','back'))
);
CREATE INDEX idx_product_image_links_image ON product_image_links(image_id);

-- Modelo de equipamento. A geometria (módulos e prateleiras) é um documento:
-- sempre lida e gravada inteira, com revisão própria.
CREATE TABLE fixtures (
    id                  TEXT PRIMARY KEY,
    company_id          TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code                VARCHAR(30) NOT NULL,
    code_key            VARCHAR(30) NOT NULL,
    name                VARCHAR(120) NOT NULL,
    type                VARCHAR(20) NOT NULL,
    width               NUMERIC(12,2) NOT NULL,
    height              NUMERIC(12,2) NOT NULL,
    depth               NUMERIC(12,2) NOT NULL,
    shelf_count         INTEGER NOT NULL,
    active              BOOLEAN NOT NULL DEFAULT TRUE,
    geometry_revision   TEXT,
    modules             JSONB,
    seq                 BIGSERIAL,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code_key)
);

CREATE TABLE store_fixtures (
    id         TEXT PRIMARY KEY,
    company_id TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    store_id   TEXT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    fixture_id TEXT NOT NULL REFERENCES fixtures(id),
    aisle      VARCHAR(60) NOT NULL,
    position   VARCHAR(40) NOT NULL,
    category   VARCHAR(120) NOT NULL DEFAULT '',
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    revision   INTEGER NOT NULL DEFAULT 1,
    seq        BIGSERIAL
);
CREATE INDEX idx_store_fixtures_store ON store_fixtures(store_id, seq DESC);

CREATE TABLE assortment (
    company_id TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    store_id   TEXT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    stock      INTEGER NOT NULL DEFAULT 0,
    price      NUMERIC(12,2) NOT NULL DEFAULT 0,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    seq        BIGSERIAL,
    PRIMARY KEY (store_id, product_id)
);

CREATE TABLE projects (
    id          TEXT PRIMARY KEY,
    company_id  TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name        VARCHAR(120) NOT NULL,
    description VARCHAR(1000) NOT NULL DEFAULT '',
    objective   VARCHAR(1000) NOT NULL DEFAULT '',
    category    VARCHAR(120) NOT NULL DEFAULT '',
    store_ids   JSONB NOT NULL DEFAULT '[]',
    cluster_ids JSONB NOT NULL DEFAULT '[]',
    owners      JSONB NOT NULL DEFAULT '[]',
    priority    VARCHAR(10) NOT NULL DEFAULT 'normal',
    status      VARCHAR(20) NOT NULL DEFAULT 'planned',
    start_date  VARCHAR(10) NOT NULL DEFAULT '',
    due_date    VARCHAR(10) NOT NULL DEFAULT '',
    revision    INTEGER NOT NULL DEFAULT 1,
    seq         BIGSERIAL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- document guarda o DraftDocument (docs/PLANOGRAM_SCHEMA.md) do planograma
-- editável. Planogramas sem documento são registros de catálogo/histórico.
CREATE TABLE planograms (
    id           TEXT PRIMARY KEY,
    company_id   TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code         VARCHAR(30) NOT NULL,
    name         VARCHAR(160) NOT NULL,
    category     VARCHAR(120) NOT NULL,
    owner        VARCHAR(120) NOT NULL,
    version      INTEGER NOT NULL DEFAULT 1,
    status       VARCHAR(10) NOT NULL,
    project_id   TEXT REFERENCES projects(id) ON DELETE SET NULL,
    document     JSONB,
    -- Resumo da última solicitação de aprovação ({ id, status, comment }).
    latest_approval JSONB,
    seq          BIGSERIAL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_planograms_status CHECK (status IN ('draft','review','approved','published','executed'))
);
CREATE INDEX idx_planograms_company ON planograms(company_id, seq DESC);

CREATE TABLE planogram_stores (
    planogram_id TEXT NOT NULL REFERENCES planograms(id) ON DELETE CASCADE,
    store_id     TEXT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    seq          BIGSERIAL,
    PRIMARY KEY (planogram_id, store_id)
);
CREATE INDEX idx_planogram_stores_store ON planogram_stores(store_id);

-- O histórico de aprovação sobrevive à exclusão do planograma: planogram_id não
-- é chave estrangeira, e document guarda a cópia enviada.
CREATE TABLE approvals (
    id             TEXT PRIMARY KEY,
    company_id     TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    planogram_id   TEXT NOT NULL,
    name           VARCHAR(160) NOT NULL,
    code           VARCHAR(30) NOT NULL,
    store_id       TEXT NOT NULL,
    store_name     VARCHAR(120) NOT NULL,
    draft_revision INTEGER NOT NULL,
    status         VARCHAR(10) NOT NULL,
    submitted_by   VARCHAR(120) NOT NULL,
    submitted_at   TIMESTAMPTZ NOT NULL,
    decided_by     VARCHAR(120),
    decided_at     TIMESTAMPTZ,
    comment        VARCHAR(1000) NOT NULL DEFAULT '',
    document       JSONB NOT NULL,
    seq            BIGSERIAL,
    CONSTRAINT chk_approvals_status CHECK (status IN ('pending','approved','returned'))
);
CREATE INDEX idx_approvals_planogram ON approvals(planogram_id, seq DESC);

CREATE TABLE publications (
    id             TEXT PRIMARY KEY,
    company_id     TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    planogram_id   TEXT NOT NULL,
    planogram      VARCHAR(160) NOT NULL,
    version        INTEGER NOT NULL,
    owner          VARCHAR(120) NOT NULL,
    store_ids      JSONB NOT NULL DEFAULT '[]',
    published_at   TIMESTAMPTZ NOT NULL,
    due_at         TIMESTAMPTZ NOT NULL,
    execution_rate NUMERIC(5,2) NOT NULL DEFAULT 0,
    status         VARCHAR(10) NOT NULL,
    seq            BIGSERIAL,
    CONSTRAINT chk_publications_status CHECK (status IN ('scheduled','active','closed'))
);

-- Execução de uma publicação em uma loja.
CREATE TABLE executions (
    id             TEXT PRIMARY KEY,
    company_id     TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    publication_id TEXT NOT NULL REFERENCES publications(id) ON DELETE CASCADE,
    store_id       TEXT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    status         VARCHAR(12) NOT NULL,
    execution_rate NUMERIC(5,2) NOT NULL DEFAULT 0,
    due_at         TIMESTAMPTZ NOT NULL,
    completed_at   TIMESTAMPTZ,
    seq            BIGSERIAL,
    CONSTRAINT chk_executions_status CHECK (status IN ('pending','in_progress','done'))
);
CREATE INDEX idx_executions_store ON executions(store_id, seq);

CREATE TABLE notifications (
    id          TEXT PRIMARY KEY,
    company_id  TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    kind        VARCHAR(12) NOT NULL,
    title       VARCHAR(160) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    target      TEXT,
    read        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    seq         BIGSERIAL
);
CREATE INDEX idx_notifications_company ON notifications(company_id, created_at DESC);

-- Importação de produtos por CSV. As linhas lidas e o resultado da validação são
-- guardados com o job, para a revisão paginada e para a execução usarem a mesma
-- leitura.
CREATE TABLE imports (
    id                TEXT PRIMARY KEY,
    company_id        TEXT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    type              VARCHAR(20) NOT NULL DEFAULT 'products',
    file_name         VARCHAR(255) NOT NULL,
    status            VARCHAR(25) NOT NULL,
    created_by        VARCHAR(120) NOT NULL,
    total             INTEGER NOT NULL DEFAULT 0,
    result            JSONB,
    options           JSONB NOT NULL,
    columns           JSONB NOT NULL,
    sample            JSONB NOT NULL,
    suggested_mapping JSONB NOT NULL,
    mapping           JSONB,
    validation        JSONB,
    failure           TEXT,
    create_categories BOOLEAN NOT NULL DEFAULT FALSE,
    rows              JSONB NOT NULL,
    checked           JSONB,
    due_at            TIMESTAMPTZ,
    seq               BIGSERIAL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ,
    CONSTRAINT chk_imports_status CHECK (status IN
        ('uploaded','validated','processing','completed','completed_with_errors','failed'))
);
CREATE INDEX idx_imports_company ON imports(company_id, seq DESC);
CREATE INDEX idx_imports_processing ON imports(due_at) WHERE status = 'processing';

-- +goose Down
DROP TABLE IF EXISTS imports, notifications, executions, publications, approvals,
    planogram_stores, planograms, projects, assortment, store_fixtures, fixtures,
    product_image_links, products, images, categories, store_clusters, clusters, stores,
    auth_challenges, memberships CASCADE;
ALTER TABLE sessions DROP COLUMN active_company_id;
DROP TABLE companies;

ALTER TABLE users DROP COLUMN mfa_secret, DROP COLUMN email_verified_at;
ALTER TABLE users DROP CONSTRAINT chk_users_status;
UPDATE users SET status = 'disabled' WHERE status = 'locked';
ALTER TABLE users ADD CONSTRAINT chk_users_status CHECK (status IN ('active','disabled'));
ALTER TABLE users ADD COLUMN role VARCHAR(20) NOT NULL DEFAULT 'viewer';
ALTER TABLE users ADD COLUMN scope_all_stores BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE users ADD CONSTRAINT chk_users_role CHECK (role IN ('admin','editor','viewer'));

-- Tabelas da versão anterior (0002, 0003 e 0004), recriadas vazias para as
-- migrations anteriores poderem ser revertidas.
CREATE TABLE files (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    storage_key   TEXT NOT NULL UNIQUE,
    original_name TEXT NOT NULL,
    content_type  VARCHAR(100) NOT NULL,
    size_bytes    BIGINT NOT NULL,
    checksum      CHAR(64) NOT NULL,
    owner_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ
);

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

CREATE TABLE user_stores (
    user_id  UUID NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
    store_id UUID NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, store_id)
);

