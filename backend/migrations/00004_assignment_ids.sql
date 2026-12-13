-- role_rights and platform_assignments get an id primary key, so the audit log names every row
-- as <table>/<id> (#178). Their natural keys stay as UNIQUE constraints. 00002_roles.sql is
-- deployed and not edited. See docs/operations/access/memberships.md#role_rights,
-- #platform_assignments and docs/operations/access/audit.md#the-payload.

-- +goose Up
-- Existing rows (the seeded Administrator rights, any assignments) get an id from the default,
-- which is then dropped: ids are given by the code, as on every other table.
ALTER TABLE role_rights ADD COLUMN id UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE role_rights DROP CONSTRAINT role_rights_pkey;
ALTER TABLE role_rights ADD PRIMARY KEY (id);
ALTER TABLE role_rights ADD CONSTRAINT role_rights_role_id_right_key UNIQUE (role_id, "right");
ALTER TABLE role_rights ALTER COLUMN id DROP DEFAULT;

ALTER TABLE platform_assignments ADD COLUMN id UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE platform_assignments DROP CONSTRAINT platform_assignments_pkey;
ALTER TABLE platform_assignments ADD PRIMARY KEY (id);
ALTER TABLE platform_assignments
    ADD CONSTRAINT platform_assignments_user_id_role_id_key UNIQUE (user_id, role_id);
ALTER TABLE platform_assignments ALTER COLUMN id DROP DEFAULT;

-- +goose Down
ALTER TABLE platform_assignments DROP CONSTRAINT platform_assignments_user_id_role_id_key;
ALTER TABLE platform_assignments DROP CONSTRAINT platform_assignments_pkey;
ALTER TABLE platform_assignments DROP COLUMN id;
ALTER TABLE platform_assignments ADD PRIMARY KEY (user_id, role_id);

ALTER TABLE role_rights DROP CONSTRAINT role_rights_role_id_right_key;
ALTER TABLE role_rights DROP CONSTRAINT role_rights_pkey;
ALTER TABLE role_rights DROP COLUMN id;
ALTER TABLE role_rights ADD PRIMARY KEY (role_id, "right");
