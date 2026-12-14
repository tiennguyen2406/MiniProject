-- +goose Up
ALTER TABLE mini_stock.reservations
    DROP CONSTRAINT IF EXISTS reservations_status_check;

ALTER TABLE mini_stock.reservations
    ADD CONSTRAINT reservations_status_check
    CHECK (status IN ('HELD', 'RELEASED'));

-- +goose Down
ALTER TABLE mini_stock.reservations
    DROP CONSTRAINT IF EXISTS reservations_status_check;

ALTER TABLE mini_stock.reservations
    ADD CONSTRAINT reservations_status_check
    CHECK (status IN ('HELD'));
