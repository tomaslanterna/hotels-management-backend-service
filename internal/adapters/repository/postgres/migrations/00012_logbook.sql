-- Libro de novedades: lo que pasó en el turno, dónde, y si quedó pendiente.

-- +goose Up
CREATE TABLE logbook_entries (
    id              UUID PRIMARY KEY,  -- lo genera el cliente: un reintento no duplica
    hotel_id        UUID NOT NULL REFERENCES hotels(id),
    sector_id       UUID REFERENCES sectors(id),
    place_detail    TEXT,
    body            TEXT NOT NULL CHECK (btrim(body) <> ''),
    occurred_at     TIMESTAMPTZ NOT NULL,
    local_date      DATE NOT NULL,     -- día de la novedad en la zona horaria del hotel
    start_time      TIME,
    end_time        TIME,
    author_id       VARCHAR(64) NOT NULL REFERENCES users(id),
    pending         BOOLEAN NOT NULL DEFAULT false,
    pending_note    TEXT,
    resolved_at     TIMESTAMPTZ,
    resolved_by     VARCHAR(64) REFERENCES users(id),
    resolution_note TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (NOT (pending AND resolved_at IS NOT NULL)),
    CHECK ((resolved_at IS NULL) = (resolved_by IS NULL))
);
CREATE INDEX logbook_entries_hotel_occurred_idx ON logbook_entries (hotel_id, occurred_at DESC, id DESC);
CREATE INDEX logbook_entries_hotel_sector_idx ON logbook_entries (hotel_id, sector_id, occurred_at DESC);
CREATE INDEX logbook_entries_hotel_pending_idx ON logbook_entries (hotel_id, occurred_at DESC, id DESC) WHERE pending;

-- +goose Down
DROP TABLE IF EXISTS logbook_entries;
