-- +goose Up
-- Nullable de proposito: quem se auto-registra e o usuario do seed nao tem criador.
ALTER TABLE users ADD COLUMN created_by UUID REFERENCES users(id);

-- +goose Down
ALTER TABLE users DROP COLUMN created_by;
