-- The admin role runs the token command. It reads Companies and manages API
-- tokens. It cannot read Accounts or change the schema.
--
-- Passwords are not stored in the repository. The deployment sets a password on
-- each login role from its secret store.
--
-- NOREPLICATION and NOBYPASSRLS make the security posture explicit, as for the
-- service role in V2.

CREATE ROLE sbs_admin
    LOGIN
    NOSUPERUSER
    NOCREATEDB
    NOCREATEROLE
    NOREPLICATION
    NOBYPASSRLS;

COMMENT ON ROLE sbs_admin IS 'Runs the token command.';

-- The admin role can use the schema but cannot create objects in it.
GRANT USAGE ON SCHEMA public TO sbs_admin;

-- The token command finds a Company by name.
GRANT SELECT ON companies TO sbs_admin;

-- The token command creates and revokes tokens. It never deletes them.
GRANT SELECT, INSERT, UPDATE ON api_tokens TO sbs_admin;

-- Identity columns use sequences.
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO sbs_admin;
