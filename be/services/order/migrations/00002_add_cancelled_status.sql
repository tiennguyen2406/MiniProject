-- +goose Up
ALTER TABLE mini_order.orders
    DROP CONSTRAINT IF EXISTS orders_status_check;

ALTER TABLE mini_order.orders
    ADD CONSTRAINT orders_status_check
    CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'RESERVED', 'OUT_OF_STOCK', 'REJECTED', 'CANCELLED'));

-- +goose Down
ALTER TABLE mini_order.orders
    DROP CONSTRAINT IF EXISTS orders_status_check;

ALTER TABLE mini_order.orders
    ADD CONSTRAINT orders_status_check
    CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'RESERVED', 'OUT_OF_STOCK', 'REJECTED'));
