-- +goose Up
CREATE TABLE mini_order.audit_logs (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL,
    order_id    uuid        NOT NULL REFERENCES mini_order.orders(id),
    actor       text        NOT NULL,
    action      text        NOT NULL CHECK (action IN ('APPROVE', 'REJECT')),
    from_status text        NOT NULL,
    to_status   text        NOT NULL,
    reason      text,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_logs_order ON mini_order.audit_logs (tenant_id, order_id, created_at);

ALTER TABLE mini_order.audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE mini_order.audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON mini_order.audit_logs
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

GRANT SELECT, INSERT ON mini_order.audit_logs TO mini_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mini_order.forbid_audit_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only (UPDATE and DELETE are forbidden)';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_audit_logs_immutable
    BEFORE UPDATE OR DELETE ON mini_order.audit_logs
    FOR EACH ROW EXECUTE FUNCTION mini_order.forbid_audit_mutation();

-- +goose Down
DROP TRIGGER IF EXISTS trg_audit_logs_immutable ON mini_order.audit_logs;
DROP FUNCTION IF EXISTS mini_order.forbid_audit_mutation();
DROP TABLE IF EXISTS mini_order.audit_logs;
