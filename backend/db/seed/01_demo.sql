-- Dados de demonstracao para desenvolvimento. Aplicado por `make db-seed`.
--
-- Idempotente: rodar duas vezes nao duplica nada. O usuario admin **nao** esta aqui
-- — a senha precisa de Argon2, entao ele e criado pelo `cmd/cli seed`, pelo mesmo
-- caminho de criacao que a API usa.

INSERT INTO stores (name, erp_code, address, city, state, region, cluster, store_type, sales_area, num_aisles, status)
SELECT 'Loja Demo Centro', 'DEMO-001', 'Rua Principal, 100', 'Sao Paulo', 'SP', 'Sudeste', 'Premium', 'Supermercado', 950.00, 12, 'Ativa'
WHERE NOT EXISTS (SELECT 1 FROM stores WHERE erp_code = 'DEMO-001' AND deleted_at IS NULL);

INSERT INTO stores (name, erp_code, city, state, region, cluster, store_type, sales_area, num_aisles, status)
SELECT 'Loja Demo Norte', 'DEMO-002', 'Belo Horizonte', 'MG', 'Sudeste', 'Padrao', 'Mercado', 420.00, 7, 'Ativa'
WHERE NOT EXISTS (SELECT 1 FROM stores WHERE erp_code = 'DEMO-002' AND deleted_at IS NULL);

INSERT INTO equipment (name, equipment_type, height, width, depth_cm, num_shelves, shelf_heights, max_weight_per_shelf, color, aisle, position, status)
SELECT 'Gondola Demo Bebidas', 'Gondola', 180.00, 120.00, 45.00, 4, ARRAY[45.00,45.00,45.00,45.00]::NUMERIC(8,2)[], 40.00, '#475569', 'A1', 'Entrada', 'Disponivel'
WHERE NOT EXISTS (SELECT 1 FROM equipment WHERE name = 'Gondola Demo Bebidas' AND deleted_at IS NULL);

INSERT INTO equipment (name, equipment_type, height, width, depth_cm, num_shelves, shelf_heights, max_weight_per_shelf, color, aisle, status)
SELECT 'Ilha Demo Frios', 'Ilha', 90.00, 200.00, 80.00, 2, ARRAY[40.00,50.00]::NUMERIC(8,2)[], 60.00, '#0ea5e9', 'B2', 'Disponivel'
WHERE NOT EXISTS (SELECT 1 FROM equipment WHERE name = 'Ilha Demo Frios' AND deleted_at IS NULL);

INSERT INTO products (erp_code, barcode, description, brand, category, supplier, weight, height, width, depth, dominant_color, packaging, min_facing, max_facing, price, cost, monthly_sales, status)
SELECT 'DEMO-P001', '7890000000101', 'Refrigerante Cola 2L', 'Marca A', 'Bebidas', 'Distribuidora A', 2.100, 32.00, 11.00, 11.00, '#dc2626', 'Garrafa', 2, 8, 8.99, 5.40, 430.00, 'Ativo'
WHERE NOT EXISTS (SELECT 1 FROM products WHERE barcode = '7890000000101' AND deleted_at IS NULL);

INSERT INTO products (erp_code, barcode, description, brand, category, weight, height, width, depth, dominant_color, packaging, min_facing, max_facing, price, cost, monthly_sales, status)
SELECT 'DEMO-P002', '7890000000102', 'Agua Mineral 1,5L', 'Fonte Azul', 'Bebidas', 1.550, 30.00, 9.00, 9.00, '#0284c7', 'Garrafa', 3, 10, 3.49, 1.80, 780.00, 'Ativo'
WHERE NOT EXISTS (SELECT 1 FROM products WHERE barcode = '7890000000102' AND deleted_at IS NULL);

INSERT INTO products (erp_code, barcode, description, brand, category, weight, height, width, depth, dominant_color, packaging, min_facing, max_facing, price, cost, monthly_sales, status)
SELECT 'DEMO-P003', '7890000000103', 'Suco Uva 1L', 'Campo Bom', 'Bebidas', 1.050, 22.00, 7.00, 7.00, '#7c3aed', 'Caixa', 2, 7, 6.79, 3.90, 260.00, 'Ativo'
WHERE NOT EXISTS (SELECT 1 FROM products WHERE barcode = '7890000000103' AND deleted_at IS NULL);

INSERT INTO products (erp_code, barcode, description, brand, category, department, weight, height, width, depth, packaging, min_facing, max_facing, price, cost, monthly_sales, status)
SELECT 'DEMO-P004', '7890000000104', 'Biscoito Recheado 140g', 'Doce Vida', 'Mercearia', 'Secos', 0.140, 18.00, 6.00, 4.00, 'Pacote', 4, 12, 4.20, 2.10, 1200.00, 'Ativo'
WHERE NOT EXISTS (SELECT 1 FROM products WHERE barcode = '7890000000104' AND deleted_at IS NULL);

-- Um planograma de demonstracao, ligando a primeira loja ao primeiro equipamento.
INSERT INTO planograms (name, store_id, equipment_id, category, scenario, status, layout_data, total_products, space_utilization)
SELECT 'Bebidas Demo - Padrao',
       (SELECT id FROM stores WHERE erp_code = 'DEMO-001' AND deleted_at IS NULL LIMIT 1),
       (SELECT id FROM equipment WHERE name = 'Gondola Demo Bebidas' AND deleted_at IS NULL LIMIT 1),
       'Bebidas', 'Padrao', 'Rascunho',
       '{"bays": 1, "shelves": [{"id": "s1", "height": 45, "products": []}]}'::JSONB,
       0, 0.00
WHERE NOT EXISTS (SELECT 1 FROM planograms WHERE name = 'Bebidas Demo - Padrao')
  AND EXISTS (SELECT 1 FROM stores WHERE erp_code = 'DEMO-001' AND deleted_at IS NULL)
  AND EXISTS (SELECT 1 FROM equipment WHERE name = 'Gondola Demo Bebidas' AND deleted_at IS NULL);
