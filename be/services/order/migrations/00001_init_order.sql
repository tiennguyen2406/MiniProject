-- +goose Up
CREATE SCHEMA IF NOT EXISTS mini_order;

CREATE TABLE mini_order.orders (
    id            uuid          PRIMARY KEY,
    tenant_id     uuid          NOT NULL,
    code          text          NOT NULL,
    status        text          NOT NULL CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'RESERVED', 'OUT_OF_STOCK', 'REJECTED')),
    created_by    text          NOT NULL,
    decided_by    text,
    reject_reason text,
    total_amount  numeric(18,2) NOT NULL CHECK (total_amount >= 0),
    currency_code char(3)       NOT NULL DEFAULT 'VND' CHECK (currency_code = 'VND'),
    created_at    timestamptz   NOT NULL DEFAULT now(),
    updated_at    timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT uq_orders_tenant_code UNIQUE (tenant_id, code)
);

CREATE TABLE mini_order.order_lines (
    id          uuid          PRIMARY KEY,
    tenant_id   uuid          NOT NULL,
    order_id    uuid          NOT NULL REFERENCES mini_order.orders(id),
    sku         text          NOT NULL,
    quantity    integer       NOT NULL CHECK (quantity > 0),
    unit_price  numeric(18,2) NOT NULL CHECK (unit_price >= 0),
    line_amount numeric(18,2) NOT NULL CHECK (line_amount >= 0),
    CONSTRAINT uq_order_lines_tenant_order_sku UNIQUE (tenant_id, order_id, sku)
);

CREATE TABLE mini_order.order_counters (
    tenant_id uuid   PRIMARY KEY,
    last_no   bigint NOT NULL DEFAULT 0 CHECK (last_no >= 0)
);

CREATE TABLE mini_order.idempotency_keys (
    tenant_id  uuid        NOT NULL,
    user_id    text        NOT NULL,
    key        uuid        NOT NULL,
    order_id   uuid        NOT NULL REFERENCES mini_order.orders(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id, key)
);

CREATE TABLE mini_order.outbox (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL,
    type         text        NOT NULL,
    payload      jsonb       NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);

CREATE TABLE mini_order.inbox (
    tenant_id    uuid        NOT NULL,
    consumer     text        NOT NULL,
    event_id     uuid        NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, consumer, event_id)
);

ALTER TABLE mini_order.orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.orders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.orders
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE mini_order.order_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.order_lines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.order_lines
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE mini_order.order_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.order_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.order_counters
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE mini_order.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.idempotency_keys
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE mini_order.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.outbox FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.outbox
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE mini_order.inbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.inbox FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.inbox
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

GRANT USAGE ON SCHEMA mini_order TO mini_app, mini_relay;
GRANT SELECT, INSERT, UPDATE ON
    mini_order.orders,
    mini_order.order_lines,
    mini_order.order_counters,
    mini_order.idempotency_keys,
    mini_order.outbox,
    mini_order.inbox
TO mini_app;
GRANT SELECT, UPDATE ON mini_order.outbox TO mini_relay;

-- +goose Down
DROP SCHEMA IF EXISTS mini_order CASCADE;
