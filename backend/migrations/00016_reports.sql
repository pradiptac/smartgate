-- +goose Up
-- Reports about a period look at every location.
CREATE INDEX bookings_schedule_idx ON visitor_bookings (tenant_id, scheduled_start);

-- +goose Down
DROP INDEX bookings_schedule_idx;
