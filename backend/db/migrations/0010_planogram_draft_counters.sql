-- +goose Up
-- Numeração dos rascunhos criados no editor (PL-R0001, PL-R0002…), por empresa,
-- como nextDraftNumber em src/mocks/data.ts. O contador só avança: o código de
-- um rascunho excluído não é reaproveitado. A linha nasce no primeiro rascunho
-- da empresa, e o TRUNCATE ... CASCADE da demonstração (via companies) zera a
-- numeração junto com os dados.
CREATE TABLE planogram_draft_counters (
    company_id  TEXT PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
    last_number INTEGER NOT NULL CHECK (last_number > 0)
);

-- +goose Down
DROP TABLE IF EXISTS planogram_draft_counters;
