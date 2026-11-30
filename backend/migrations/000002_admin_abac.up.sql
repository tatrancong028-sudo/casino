CREATE TABLE admins (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    key_hash TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    attrs JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE abac_policies (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    action TEXT NOT NULL,
    effect TEXT NOT NULL CHECK (effect IN ('permit', 'deny')),
    when_expr JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE TABLE admin_audit_log (
    id UUID PRIMARY KEY,
    admin_id UUID REFERENCES admins (id),
    action TEXT NOT NULL,
    effect TEXT NOT NULL,
    policy_name TEXT NOT NULL DEFAULT '',
    resource JSONB NOT NULL DEFAULT '{}'::jsonb,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX admin_audit_log_admin_created_idx ON admin_audit_log (admin_id, created_at DESC);
