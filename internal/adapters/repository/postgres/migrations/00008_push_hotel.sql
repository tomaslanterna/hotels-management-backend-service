-- Suscripciones push por hotel: los avisos van solo a usuarios del mismo hotel.

-- +goose Up
ALTER TABLE push_subscriptions ADD COLUMN hotel_id UUID REFERENCES hotels(id);

UPDATE push_subscriptions p SET hotel_id = u.hotel_id
FROM users u
WHERE p.hotel_id IS NULL AND u.id = p.user_id AND u.hotel_id IS NOT NULL;

UPDATE push_subscriptions SET hotel_id = (SELECT id FROM hotels ORDER BY created_at, id LIMIT 1)
WHERE hotel_id IS NULL;

CREATE INDEX push_subscriptions_hotel_user_idx ON push_subscriptions (hotel_id, user_id);
CREATE INDEX push_subscriptions_hotel_role_idx ON push_subscriptions (hotel_id, user_role);

-- +goose Down
DROP INDEX IF EXISTS push_subscriptions_hotel_role_idx;
DROP INDEX IF EXISTS push_subscriptions_hotel_user_idx;
ALTER TABLE push_subscriptions DROP COLUMN IF EXISTS hotel_id;
