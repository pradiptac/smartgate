-- +goose Up
-- Database roles and the helpers every tenant table depends on.
-- See docs/decisions/ADR-0002-tenant-isolation.md.

-- +goose StatementBegin
DO $$
DECLARE
    role_name TEXT;
BEGIN
    FOREACH role_name IN ARRAY ARRAY['gatepass_app', 'gatepass_worker', 'gatepass_platform'] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = role_name) THEN
            BEGIN
                EXECUTE format('CREATE ROLE %I NOLOGIN NOBYPASSRLS', role_name);
            EXCEPTION WHEN duplicate_object OR unique_violation THEN
                -- Roles belong to the cluster. Another database's migration got there first.
                NULL;
            END;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO gatepass_app, gatepass_worker, gatepass_platform;

CREATE SCHEMA app;
GRANT USAGE ON SCHEMA app TO gatepass_app, gatepass_worker, gatepass_platform;

-- NULL when no tenant is set, so that every policy comparison fails and no row is
-- visible. After SET LOCAL ends, PostgreSQL reports '' and not NULL, hence nullif.
CREATE FUNCTION app.current_tenant_id() RETURNS UUID
LANGUAGE sql STABLE PARALLEL SAFE
AS $$ SELECT nullif(current_setting('app.tenant_id', true), '')::uuid $$;

-- +goose StatementBegin
CREATE FUNCTION app.set_updated_at() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION app.reject_change() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd

-- Call once for every table that has a tenant_id column. Enables RLS, grants the API
-- and worker roles the given privileges, and maintains updated_at if the column exists.
-- +goose StatementBegin
CREATE PROCEDURE app.protect_tenant_table(target REGCLASS, privileges TEXT DEFAULT 'SELECT, INSERT, UPDATE')
LANGUAGE plpgsql
AS $$
BEGIN
    EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', target);
    EXECUTE format(
        'CREATE POLICY tenant_isolation ON %s
           USING (tenant_id = (SELECT app.current_tenant_id()))
           WITH CHECK (tenant_id = (SELECT app.current_tenant_id()))', target);
    EXECUTE format('GRANT %s ON %s TO gatepass_app, gatepass_worker', privileges, target);

    IF EXISTS (SELECT 1 FROM pg_attribute
               WHERE attrelid = target AND attname = 'updated_at' AND NOT attisdropped) THEN
        EXECUTE format(
            'CREATE TRIGGER set_updated_at BEFORE UPDATE ON %s
               FOR EACH ROW EXECUTE FUNCTION app.set_updated_at()', target);
    END IF;
END
$$;
-- +goose StatementEnd

-- Rejects a status change that is not listed. Arguments are 'from>to' pairs, so the
-- allowed transitions can be read where the trigger is created.
-- +goose StatementBegin
CREATE FUNCTION app.check_status_transition() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.status IS DISTINCT FROM OLD.status
       AND NOT (OLD.status || '>' || NEW.status) = ANY (TG_ARGV) THEN
        RAISE EXCEPTION '% cannot change from % to %', TG_TABLE_NAME, OLD.status, NEW.status
            USING ERRCODE = 'check_violation', CONSTRAINT = TG_TABLE_NAME || '_status_transition';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA app CASCADE;
-- Roles belong to the cluster and may be in use by another database, so they stay.
