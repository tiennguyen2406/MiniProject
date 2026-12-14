-- name: ListStockItems :many
SELECT tenant_id, sku, name, unit_price, currency_code, on_hand, reserved
FROM mini_stock.stock_items
ORDER BY sku;

-- name: GetStockItemsBySKUs :many
SELECT tenant_id, sku, name, unit_price, currency_code, on_hand, reserved
FROM mini_stock.stock_items
WHERE sku = ANY($1::text[])
ORDER BY sku;

-- name: LockStockItemsBySKUs :many
SELECT tenant_id, sku, name, unit_price, currency_code, on_hand, reserved
FROM mini_stock.stock_items
WHERE sku = ANY($1::text[])
ORDER BY sku
FOR UPDATE;

-- name: AddStockReserved :exec
UPDATE mini_stock.stock_items
SET reserved = reserved + $2
WHERE sku = $1;

-- name: ReleaseStockReserved :exec
UPDATE mini_stock.stock_items
SET reserved = reserved - $2
WHERE sku = $1;

-- name: AdjustStockOnHand :one
UPDATE mini_stock.stock_items
SET on_hand = on_hand + $2
WHERE sku = $1
RETURNING tenant_id, sku, name, unit_price, currency_code, on_hand, reserved;

-- name: GetReservationByOrderIDForUpdate :one
SELECT id, tenant_id, order_id, status, created_at
FROM mini_stock.reservations
WHERE order_id = $1
FOR UPDATE;

-- name: ListReservationLinesByReservationID :many
SELECT tenant_id, reservation_id, sku, quantity
FROM mini_stock.reservation_lines
WHERE reservation_id = $1
ORDER BY sku;

-- name: UpdateReservationStatus :exec
UPDATE mini_stock.reservations
SET status = $2
WHERE id = $1;

-- name: InsertReservation :exec
INSERT INTO mini_stock.reservations (
    id, tenant_id, order_id, status, created_at
) VALUES (
    $1, $2, $3, $4, $5
);

-- name: InsertReservationLine :exec
INSERT INTO mini_stock.reservation_lines (
    tenant_id, reservation_id, sku, quantity
) VALUES (
    $1, $2, $3, $4
);

-- name: InsertOutbox :exec
INSERT INTO mini_stock.outbox (
    id, tenant_id, type, payload, created_at
) VALUES (
    $1, $2, $3, $4, $5
);

-- name: RecordInbox :execrows
INSERT INTO mini_stock.inbox (
    tenant_id, consumer, event_id
) VALUES (
    $1, $2, $3
) ON CONFLICT DO NOTHING;
