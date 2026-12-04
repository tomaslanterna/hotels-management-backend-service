-- Habitación fuera de servicio por una orden (para el % de horas-habitación
-- bloqueadas de los reportes). Expansión: columna nueva con DEFAULT constante
-- (en Postgres 11+ no reescribe la tabla). Se aplica ANTES del deploy de la
-- API que la usa (RequiredSchemaVersion = 16); la API anterior la ignora.

-- +goose Up
ALTER TABLE orders ADD COLUMN room_out_of_service BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE orders DROP COLUMN IF EXISTS room_out_of_service;
