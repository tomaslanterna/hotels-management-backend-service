-- Cantidad de cocinas del hotel: el gas se reparte por cocina (m³ por cocina y
-- día), no por habitación. Expansión: columna nueva con DEFAULT constante (en
-- Postgres 11+ no reescribe la tabla). Se aplica ANTES del deploy de la API que
-- la usa (RequiredSchemaVersion = 18); la API anterior la ignora. Cada hotel
-- arranca con 1 cocina y se ajusta con PATCH /v1/hotels/{id} { "kitchens": n }.

-- +goose Up
ALTER TABLE hotels ADD COLUMN kitchens INT NOT NULL DEFAULT 1
    CONSTRAINT hotels_kitchens_check CHECK (kitchens BETWEEN 1 AND 50);

-- +goose Down
ALTER TABLE hotels DROP COLUMN IF EXISTS kitchens;
