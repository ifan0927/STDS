-- +goose Up
ALTER TABLE leasing_room ADD COLUMN has_meter boolean NOT NULL DEFAULT true;
UPDATE leasing_room SET has_meter = false WHERE type = 'parking';

COMMENT ON COLUMN leasing_room.has_meter IS '房間是否設有電表';

-- +goose Down
ALTER TABLE leasing_room DROP COLUMN has_meter;
