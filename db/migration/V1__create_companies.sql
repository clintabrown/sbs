-- Baseline migration.
-- The companies table is the first domain table.
CREATE TABLE companies (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE companies IS 'Banking services that hold money in accounts.';
