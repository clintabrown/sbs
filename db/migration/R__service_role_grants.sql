-- The privileges of the service role in one place.
-- This repeatable migration runs after every versioned migration.
-- It is idempotent: each statement sets the intended state.

-- The service uses the schema but never creates objects in it.
REVOKE ALL ON SCHEMA public FROM sbs_service;
GRANT USAGE ON SCHEMA public TO sbs_service;

-- Start from no table or sequence privileges.
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM sbs_service;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM sbs_service;

-- Every table is readable.
GRANT SELECT ON ALL TABLES IN SCHEMA public TO sbs_service;

-- The service writes these records.
GRANT INSERT ON accounts, book_transfers, idempotency_keys, ledger_entries,
    transfer_files, transfer_items TO sbs_service;

-- The service changes only these columns.
GRANT UPDATE (balance_cents, updated_at) ON accounts TO sbs_service;
GRANT UPDATE (accepted_count, checkpoint_row, finished_at, rejected_count, row_count, state, updated_at)
    ON transfer_files TO sbs_service;
GRANT UPDATE (book_transfer_id, reason_code, status, updated_at)
    ON transfer_items TO sbs_service;
GRANT UPDATE (response_body, response_status, transfer_file_id, updated_at)
    ON idempotency_keys TO sbs_service;

-- Identity columns use sequences.
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO sbs_service;

-- Future tables get read and insert only. A migration grants update.
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT ON TABLES TO sbs_service;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO sbs_service;
