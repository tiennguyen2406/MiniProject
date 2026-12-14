-- name: GetIdempotencyOrderID :one
SELECT order_id
FROM mini_order.idempotency_keys
WHERE user_id = $1 AND key = $2;

-- name: SaveIdempotencyKey :exec
INSERT INTO mini_order.idempotency_keys (tenant_id, user_id, key, order_id, created_at)
VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4);

-- name: NextOrderNumber :one
INSERT INTO mini_order.order_counters (tenant_id, last_no)
VALUES (current_setting('app.tenant_id')::uuid, 1)
ON CONFLICT (tenant_id) DO UPDATE
SET last_no = mini_order.order_counters.last_no + 1
RETURNING last_no;

-- name: InsertOrder :exec
INSERT INTO mini_order.orders (
    id, tenant_id, code, status, created_by, total_amount, currency_code, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
);

-- name: InsertOrderLine :exec
INSERT INTO mini_order.order_lines (
    id, tenant_id, order_id, sku, quantity, unit_price, line_amount
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
);

-- name: GetOrderByID :one
SELECT id, tenant_id, code, status, created_by, decided_by, reject_reason,
       total_amount, currency_code, created_at, updated_at
FROM mini_order.orders
WHERE id = $1;

-- name: GetOrderByIDForUpdate :one
SELECT id, tenant_id, code, status, created_by, decided_by, reject_reason,
       total_amount, currency_code, created_at, updated_at
FROM mini_order.orders
WHERE id = $1
FOR UPDATE;

-- name: ListOrderLinesByOrderID :many
SELECT id, tenant_id, order_id, sku, quantity, unit_price, line_amount
FROM mini_order.order_lines
WHERE order_id = $1
ORDER BY sku;

-- name: ListOrders :many
SELECT id, tenant_id, code, status, created_by, decided_by, reject_reason,
       total_amount, currency_code, created_at, updated_at
FROM mini_order.orders
ORDER BY created_at DESC
LIMIT $1;

-- name: UpdateOrderDecision :exec
UPDATE mini_order.orders
SET status = $2,
    decided_by = $3,
    reject_reason = $4,
    updated_at = $5
WHERE id = $1;

-- name: UpdateOrderStatus :exec
UPDATE mini_order.orders
SET status = $2,
    updated_at = $3
WHERE id = $1;

-- name: InsertOutbox :exec
INSERT INTO mini_order.outbox (
    id, tenant_id, type, payload, created_at
) VALUES (
    $1, $2, $3, $4, $5
);

-- name: RecordInbox :execrows
INSERT INTO mini_order.inbox (
    tenant_id, consumer, event_id
) VALUES (
    $1, $2, $3
) ON CONFLICT DO NOTHING;

-- name: InsertAuditLog :exec
INSERT INTO mini_order.audit_logs (
    id, tenant_id, order_id, actor, action, from_status, to_status, reason, created_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
);
