-- An Idempotency key stores the first result of an upload request.
-- A replay with the same key and request returns that result.
-- A replay with the same key and a different request is a conflict.

CREATE TABLE idempotency_keys (
    company_id       uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key  text NOT NULL,
    request_hash     bytea NOT NULL,
    response_status  integer,
    response_body    jsonb,
    transfer_file_id uuid REFERENCES transfer_files (id) ON DELETE RESTRICT,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT idempotency_keys_key_present
        CHECK (idempotency_key <> ''),
    CONSTRAINT idempotency_keys_request_hash_present
        CHECK (octet_length(request_hash) > 0),
    CONSTRAINT idempotency_keys_response_status_valid
        CHECK (response_status IS NULL OR response_status BETWEEN 100 AND 599)
);

COMMENT ON TABLE idempotency_keys IS 'The first result of an upload request, keyed by Company and Idempotency-Key.';
COMMENT ON COLUMN idempotency_keys.company_id IS 'The Company that made the request.';
COMMENT ON COLUMN idempotency_keys.idempotency_key IS 'The Idempotency-Key header value.';
COMMENT ON COLUMN idempotency_keys.request_hash IS 'The hash of the request content. A different hash is a conflict.';
COMMENT ON COLUMN idempotency_keys.response_status IS 'The HTTP status of the first response.';
COMMENT ON COLUMN idempotency_keys.response_body IS 'The body of the first response.';
COMMENT ON COLUMN idempotency_keys.transfer_file_id IS 'The Transfer file made by the request, if any.';

-- The primary key covers lookups by Company and key.
-- The service role records the result after it stages the request.
GRANT UPDATE (response_body, response_status, transfer_file_id, updated_at)
    ON idempotency_keys TO sbs_service;
