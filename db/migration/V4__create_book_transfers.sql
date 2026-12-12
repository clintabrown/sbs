-- A Book transfer moves money between two Accounts for one Company.
-- The Transfer file row that made it is recorded later on transfer_items.

-- The sending Account must belong to the Company that made the Book transfer.
ALTER TABLE accounts
    ADD CONSTRAINT accounts_company_id_id_key UNIQUE (company_id, id);

CREATE TABLE book_transfers (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    from_account_id uuid NOT NULL,
    to_account_id   uuid NOT NULL,
    amount_cents    bigint NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT book_transfers_amount_cents_positive
        CHECK (amount_cents > 0),
    CONSTRAINT book_transfers_accounts_differ
        CHECK (from_account_id <> to_account_id),
    CONSTRAINT book_transfers_from_account_fkey
        FOREIGN KEY (company_id, from_account_id)
        REFERENCES accounts (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT book_transfers_to_account_fkey
        FOREIGN KEY (to_account_id)
        REFERENCES accounts (id) ON DELETE RESTRICT
);

COMMENT ON TABLE book_transfers IS 'Instructions that moved money between two Accounts. They are never changed or deleted.';
COMMENT ON COLUMN book_transfers.company_id IS 'The Company that instructed the Book transfer.';
COMMENT ON COLUMN book_transfers.from_account_id IS 'The Account that sent the money.';
COMMENT ON COLUMN book_transfers.to_account_id IS 'The Account that received the money.';
COMMENT ON COLUMN book_transfers.amount_cents IS 'The amount moved, in whole cents.';

-- Lists the Book transfers of one Company in time order.
CREATE INDEX book_transfers_company_id_created_at_idx
    ON book_transfers (company_id, created_at);
-- Lists the Book transfers for one Account on either side.
CREATE INDEX book_transfers_from_account_id_idx
    ON book_transfers (from_account_id);
CREATE INDEX book_transfers_to_account_id_idx
    ON book_transfers (to_account_id);
