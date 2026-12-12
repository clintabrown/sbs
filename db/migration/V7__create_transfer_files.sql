-- A Transfer file is one day's set of Book transfers from one Company.
-- The API stages it, then the worker applies its rows in file order.

CREATE TABLE transfer_files (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id     uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    value_date     date NOT NULL,
    state          text NOT NULL DEFAULT 'queued',
    row_count      integer NOT NULL,
    accepted_count integer NOT NULL DEFAULT 0,
    rejected_count integer NOT NULL DEFAULT 0,
    checkpoint_row integer NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    finished_at    timestamptz,
    CONSTRAINT transfer_files_state_valid
        CHECK (state IN ('queued', 'processing', 'completed', 'failed')),
    CONSTRAINT transfer_files_row_count_non_negative
        CHECK (row_count >= 0),
    CONSTRAINT transfer_files_accepted_count_non_negative
        CHECK (accepted_count >= 0),
    CONSTRAINT transfer_files_rejected_count_non_negative
        CHECK (rejected_count >= 0),
    CONSTRAINT transfer_files_counts_within_rows
        CHECK (accepted_count + rejected_count <= row_count),
    CONSTRAINT transfer_files_checkpoint_within_rows
        CHECK (checkpoint_row >= 0 AND checkpoint_row <= row_count),
    CONSTRAINT transfer_files_finished_at_matches_state
        CHECK (
            (state IN ('completed', 'failed') AND finished_at IS NOT NULL)
            OR (state IN ('queued', 'processing') AND finished_at IS NULL)
        )
);

COMMENT ON TABLE transfer_files IS 'One day of Book transfers from one Company.';
COMMENT ON COLUMN transfer_files.company_id IS 'The Company that supplied the file.';
COMMENT ON COLUMN transfer_files.value_date IS 'The day on which the Book transfers apply.';
COMMENT ON COLUMN transfer_files.state IS 'The file state: queued, processing, completed or failed.';
COMMENT ON COLUMN transfer_files.row_count IS 'The number of rows in the file.';
COMMENT ON COLUMN transfer_files.accepted_count IS 'The number of rows applied so far.';
COMMENT ON COLUMN transfer_files.rejected_count IS 'The number of rows rejected so far.';
COMMENT ON COLUMN transfer_files.checkpoint_row IS 'The last row applied. The worker resumes after it.';
COMMENT ON COLUMN transfer_files.finished_at IS 'When the file reached completed or failed.';

-- Lists the Transfer files of one Company in upload order.
CREATE INDEX transfer_files_company_id_created_at_idx
    ON transfer_files (company_id, created_at, id);
-- Finds the next queued file for the worker without scanning finished files.
CREATE INDEX transfer_files_queued_idx
    ON transfer_files (created_at, id)
    WHERE state = 'queued';

-- The service role reads and inserts Transfer files by default.
-- It changes only the progress columns.
GRANT UPDATE (accepted_count, checkpoint_row, finished_at, rejected_count, state, updated_at)
    ON transfer_files TO sbs_service;
