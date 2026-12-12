-- Role separation for the service database.
--
-- Flyway runs as the database owner and changes the schema. In development the
-- owner is the sbs superuser. The service role runs the API and the worker. The
-- admin role for the token command is added in M7.
--
-- Passwords are not stored in the repository. The deployment sets a password on
-- each login role from its secret store.
--
-- NOREPLICATION stops the role from opening replication connections or managing
-- replication slots. Grant REPLICATION only to replication tooling.
--
-- NOBYPASSRLS keeps row-level security policies in force for the role if RLS is
-- enabled later. This matters when a policy isolates one Company from another.
-- Superusers and table owners can still bypass RLS. NOBYPASSRLS does not turn
-- RLS on; each table must enable it and define policies.
--
-- Both attributes are the defaults for a new role. They are written here so the
-- security posture is explicit and does not depend on defaults or a template
-- role.

CREATE ROLE sbs_service
    LOGIN
    NOSUPERUSER
    NOCREATEDB
    NOCREATEROLE
    NOREPLICATION
    NOBYPASSRLS;

COMMENT ON ROLE sbs_service IS 'Runs the API and the worker.';

-- The service role can use the schema but cannot create objects in it.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO sbs_service;

-- The service role starts with no table or sequence privileges.
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM sbs_service;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM sbs_service;

-- The service role reads companies. It never changes them.
GRANT SELECT ON companies TO sbs_service;

-- The readiness check reads the Flyway history.
GRANT SELECT ON flyway_schema_history TO sbs_service;

-- New tables give the service role read and insert only.
-- A migration grants update on a table that needs it.
-- These defaults apply to the role that runs the migrations.
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT ON TABLES TO sbs_service;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO sbs_service;
