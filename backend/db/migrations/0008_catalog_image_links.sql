-- +goose Up
-- Biblioteca de imagens (internal/app/catalog_images.go).
--
-- seq guarda a ordem de criação dos vínculos lateral, superior e traseiro. Em
-- GET /images/{id}/products, as posições de um produto saem como no mock: a
-- frontal primeiro e as demais na ordem em que foram vinculadas. Substituir uma
-- posição recria o vínculo, que passa para o fim.
ALTER TABLE product_image_links ADD COLUMN seq BIGSERIAL;

-- Filtro "com vínculo" da biblioteca e contagem de produtos por imagem.
CREATE INDEX idx_products_image ON products(company_id, image_id) WHERE image_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_products_image;
ALTER TABLE product_image_links DROP COLUMN seq;
