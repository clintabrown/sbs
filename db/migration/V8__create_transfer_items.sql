-- A Transfer item is one staged row of a Transfer file.
-- The worker applies the rows in row number order and records each result.

CREATE TABLE transfer_items (
    transfer_file_id uuid NOT NULL REFERENCES transfer_files (id) ON DELETE RESTRICT,
    row_number       integer NOT NULL,
    raw_row          text NOT NULL,
    status           text NOT NULL DEFAULT 'pending',
    reason_code      text,
    book_transfer_id uuid REFERENCES book_transfers (id) ON DELETE RESTRICT,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (transfer_file_id, row_number),
    CONSTRAINT transfer_items_book_transfer_id_key
        UNIQUE (book_transfer_id),
    CONSTRAINT transfer_items_row_number_positive
        CHECK (row_number > 0),
    CONSTRAINT transfer_items_raw_row_present
        CHECK (btrim(raw_row) <> ''),
    CONSTRAINT transfer_items_status_valid
        CHECK (status IN ('pending', 'accepted', 'rejected')),
    CONSTRAINT transfer_items_reason_code_valid
        CHECK (
            reason_code IS NULL OR reason_code IN (
                'ACCOUNT_NUMBER_INVALID',
                'AMOUNT_INVALID',
                'AMOUNT_TOO_SMALL',
                'AMOUNT_TOO_LARGE',
                'SAME_ACCOUNT',
                'SOURCE_ACCOUNT_UNAVAILABLE',
                'SOURCE_ACCOUNT_INACTIVE',
                'DESTINATION_ACCOUNT_UNAVAILABLE',
                'INSUFFICIENT_FUNDS'
            )
        ),
    CONSTRAINT transfer_items_reason_code_matches_status
        CHECK ((status = 'rejected') = (reason_code IS NOT NULL)),
    CONSTRAINT transfer_items_book_transfer_matches_status
        CHECK ((status = 'accepted') = (book_transfer_id IS NOT NULL))
);

COMMENT ON TABLE transfer_items IS 'Staged rows of a Transfer file and their results.';
COMMENT ON COLUMN transfer_items.transfer_file_id IS 'The Transfer file that holds the row.';
COMMENT ON COLUMN transfer_items.row_number IS 'The row position in the file, starting at one.';
COMMENT ON COLUMN transfer_items.raw_row IS 'The row as received.';
COMMENT ON COLUMN transfer_items.status IS 'The row result: pending, accepted or rejected.';
COMMENT ON COLUMN transfer_items.reason_code IS 'Why the row was rejected. NULL for other results.';
COMMENT ON COLUMN transfer_items.book_transfer_id IS 'The Book transfer made by an accepted row.';

-- The service role stages rows and records results.
-- The primary key covers reads in row order. The unique constraint on
-- book_transfer_id covers lookups by Book transfer.
GRANT UPDATE (book_transfer_id, reason_code, status, updated_at)
    ON transfer_items TO sbs_service;
