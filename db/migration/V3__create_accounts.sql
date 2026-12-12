-- Accounts hold money for one Company.
-- The account number identifies an Account across the service.

CREATE TABLE accounts (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    account_number text NOT NULL,
    balance_cents  bigint NOT NULL DEFAULT 0,
    status         text NOT NULL DEFAULT 'active',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT accounts_account_number_format
        CHECK (account_number ~ '^[0-9]{16}$'),
    CONSTRAINT accounts_account_number_key
        UNIQUE (account_number),
    CONSTRAINT accounts_balance_cents_non_negative
        CHECK (balance_cents >= 0),
    CONSTRAINT accounts_status_valid
        CHECK (status IN ('active', 'closed'))
);

COMMENT ON TABLE accounts IS 'Stores of money owned by a Company.';
COMMENT ON COLUMN accounts.account_number IS 'The 16 digit identifier of the Account.';
COMMENT ON COLUMN accounts.balance_cents IS 'The stored balance in whole cents. It is never negative.';
COMMENT ON COLUMN accounts.status IS 'The state of the Account: active or closed.';

-- Lists the Accounts of one Company.
CREATE INDEX accounts_company_id_idx ON accounts (company_id);

-- The service role reads and inserts Accounts by default.
-- It changes only the balance and the update time.
GRANT UPDATE (balance_cents, updated_at) ON accounts TO sbs_service;
