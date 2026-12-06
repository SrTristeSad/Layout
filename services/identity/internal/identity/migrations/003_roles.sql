CREATE TABLE roles (
    name TEXT PRIMARY KEY,
    description TEXT NOT NULL
);
CREATE TABLE permissions (
    name TEXT PRIMARY KEY
);
CREATE TABLE role_permissions (
    role_name TEXT NOT NULL REFERENCES roles(name),
    permission_name TEXT NOT NULL REFERENCES permissions(name),
    PRIMARY KEY (role_name, permission_name)
);
CREATE TABLE account_roles (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    role_name TEXT NOT NULL REFERENCES roles(name),
    PRIMARY KEY (account_id, role_name),
    CHECK (role_name <> 'user')
);
CREATE INDEX account_roles_role_idx ON account_roles(role_name);
CREATE TABLE role_audit (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id TEXT,
    target_id TEXT NOT NULL,
    role_name TEXT NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('bootstrap','grant','revoke')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO roles(name,description) VALUES
    ('user','Default authenticated account'),
    ('moderator','Content moderation staff'),
    ('admin','Platform administrator');
INSERT INTO permissions(name) VALUES
    ('account.self'),('moderation.access'),('administration.access'),('identity.roles.manage');
INSERT INTO role_permissions(role_name,permission_name) VALUES
    ('user','account.self'),
    ('moderator','moderation.access'),
    ('admin','moderation.access'),
    ('admin','administration.access'),
    ('admin','identity.roles.manage');
