-- A Ledger entry records one Side of a Book transfer or an Opening balance on one Account.
-- Every Book transfer makes one debit entry and one credit entry.
-- Every Opening balance makes one credit entry.

CREATE TABLE ledger_entries (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_type text NOT NULL,
    book_transfer_id uuid REFERENCES book_transfers (id) ON DELETE RESTRICT,
    account_id       uuid NOT NULL REFERENCES accounts (id) ON DELETE RESTRICT,
    side             text NOT NULL,
    amount_cents     bigint NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ledger_entries_book_transfer_id_side_key
        UNIQUE (book_transfer_id, side),
    CONSTRAINT ledger_entries_transaction_type_valid
        CHECK (transaction_type IN ('book_transfer', 'opening_balance')),
    CONSTRAINT ledger_entries_book_transfer_id_matches_type
        CHECK ((transaction_type = 'book_transfer') = (book_transfer_id IS NOT NULL)),
    CONSTRAINT ledger_entries_side_valid
        CHECK (side IN ('debit', 'credit')),
    CONSTRAINT ledger_entries_opening_balance_is_credit
        CHECK (transaction_type <> 'opening_balance' OR side = 'credit'),
    CONSTRAINT ledger_entries_amount_cents_valid
        CHECK (
            (transaction_type = 'book_transfer' AND amount_cents > 0)
            OR (transaction_type = 'opening_balance' AND amount_cents >= 0)
        )
);

COMMENT ON TABLE ledger_entries IS 'Debit and credit records for Book transfers and Opening balances. They are never changed or deleted.';
COMMENT ON COLUMN ledger_entries.transaction_type IS 'The event that made the entry: book_transfer or opening_balance.';
COMMENT ON COLUMN ledger_entries.book_transfer_id IS 'The Book transfer that made the entry. NULL for an Opening balance.';
COMMENT ON COLUMN ledger_entries.account_id IS 'The Account that the entry changes.';
COMMENT ON COLUMN ledger_entries.side IS 'The Side of the entry: debit or credit.';
COMMENT ON COLUMN ledger_entries.amount_cents IS 'The amount of the entry, in whole cents.';

-- Reads the entries of one Account in insertion order for a balance check.
CREATE INDEX ledger_entries_account_id_id_idx
    ON ledger_entries (account_id, id);

-- An Account has at most one Opening balance entry.
CREATE UNIQUE INDEX ledger_entries_opening_balance_account_id_idx
    ON ledger_entries (account_id)
    WHERE transaction_type = 'opening_balance';

-- A Ledger entry is immutable. V2 gives the service role SELECT and INSERT only,
-- so it cannot update or delete an entry.
