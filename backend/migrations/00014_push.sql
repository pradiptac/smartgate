-- +goose Up
-- One phone app holds one session, and a session has one token.
DELETE FROM push_tokens;
ALTER TABLE push_tokens ADD UNIQUE (tenant_id, session_id);

-- A phone can move to another person, or to another organization, whose rows the caller does
-- not see. Its messages must not go to the one before. This tells the caller nothing, and
-- only somebody who holds the token of a phone can take it.
-- +goose StatementBegin
CREATE FUNCTION app.release_push_token(p_token TEXT) RETURNS VOID
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ DELETE FROM public.push_tokens WHERE token = p_token $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION app.release_push_token(TEXT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.release_push_token(TEXT) TO gatepass_app;

-- +goose Down
DROP FUNCTION app.release_push_token(TEXT);
ALTER TABLE push_tokens DROP CONSTRAINT push_tokens_tenant_id_session_id_key;
