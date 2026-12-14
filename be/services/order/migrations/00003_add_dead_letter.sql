-- +goose Up
CREATE TABLE mini_order.dead_letter (
    id         uuid        PRIMARY KEY,
    tenant_id  uuid        NOT NULL,
    consumer   text        NOT NULL,
    event_id   uuid        NOT NULL,
    subject    text        NOT NULL,
    payload    jsonb       NOT NULL,
    error_msg  text        NOT NULL,
    attempts   integer     NOT NULL CHECK (attempts > 0),
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE mini_order.dead_letter ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.dead_letter FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.dead_letter
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

GRANT SELECT, INSERT ON mini_order.dead_letter TO mini_app;

-- +goose Down
DROP TABLE IF EXISTS mini_order.dead_letter;
