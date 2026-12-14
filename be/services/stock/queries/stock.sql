-- name: ListStockItems :many
SELECT tenant_id, sku, name, unit_price, currency_code, on_hand, reserved
FROM mini_stock.stock_items
ORDER BY sku;

-- name: GetStockItemsBySKUs :many
SELECT tenant_id, sku, name, unit_price, currency_code, on_hand, reserved
FROM mini_stock.stock_items
WHERE sku = ANY($1::text[])
ORDER BY sku;
