-- Roda uma vez, na inicializacao do volume do Postgres (docker-entrypoint-initdb.d).
-- `make db-reset` reaplica este arquivo manualmente, porque o entrypoint do Postgres
-- nao roda de novo depois que o volume existe.
CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS unaccent;
