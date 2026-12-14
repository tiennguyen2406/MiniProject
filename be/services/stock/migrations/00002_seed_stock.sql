-- +goose Up
-- Tenant A: 11111111-1111-1111-1111-111111111111 (3 items, DEN-01 has on_hand=1 for AC-08)
-- Tenant B: 22222222-2222-2222-2222-222222222222 (2 items)
INSERT INTO mini_stock.stock_items (tenant_id, sku, name, unit_price, currency_code, on_hand, reserved)
VALUES
    ('11111111-1111-1111-1111-111111111111', 'BAN-01', 'Bàn làm việc gỗ', 1250000.00, 'VND', 10, 0),
    ('11111111-1111-1111-1111-111111111111', 'GHE-01', 'Ghế công thái học', 2400000.00, 'VND', 5, 0),
    ('11111111-1111-1111-1111-111111111111', 'DEN-01', 'Đèn bàn chống cận', 450000.00, 'VND', 1, 0),
    ('22222222-2222-2222-2222-222222222222', 'BAN-B1', 'Bàn họp văn phòng', 3500000.00, 'VND', 8, 0),
    ('22222222-2222-2222-2222-222222222222', 'GHE-B1', 'Ghế phòng họp', 950000.00, 'VND', 20, 0)
ON CONFLICT (tenant_id, sku) DO NOTHING;

-- +goose Down
DELETE FROM mini_stock.stock_items
WHERE (tenant_id = '11111111-1111-1111-1111-111111111111' AND sku IN ('BAN-01', 'GHE-01', 'DEN-01'))
   OR (tenant_id = '22222222-2222-2222-2222-222222222222' AND sku IN ('BAN-B1', 'GHE-B1'));
