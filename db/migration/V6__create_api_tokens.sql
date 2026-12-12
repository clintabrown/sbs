-- API tokens authenticate a Company. Only the hash of a token is stored.
-- A Company can have more than one token.

CREATE TABLE api_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    token_hash bytea NOT NULL,
    prefix     text NOT NULL,
    expires_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT api_tokens_token_hash_key
        UNIQUE (token_hash),
    CONSTRAINT api_tokens_token_hash_present
        CHECK (octet_length(token_hash) > 0),
    CONSTRAINT api_tokens_prefix_present
        CHECK (prefix <> ''),
    CONSTRAINT api_tokens_expires_at_after_created_at
        CHECK (expires_at IS NULL OR expires_at > created_at),
    CONSTRAINT api_tokens_revoked_at_after_created_at
        CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

COMMENT ON TABLE api_tokens IS 'Bearer tokens for a Company. Only the hash is stored.';
COMMENT ON COLUMN api_tokens.company_id IS 'The Company that the token authenticates.';
COMMENT ON COLUMN api_tokens.token_hash IS 'The hash of the token. The token is never stored.';
COMMENT ON COLUMN api_tokens.prefix IS 'The readable prefix of the token, safe to show.';
COMMENT ON COLUMN api_tokens.expires_at IS 'When the token stops working. NULL means no expiry.';
COMMENT ON COLUMN api_tokens.revoked_at IS 'When the token was revoked. NULL means not revoked.';

-- Lists the tokens of one Company in creation order.
CREATE INDEX api_tokens_company_id_created_at_idx
    ON api_tokens (company_id, created_at);

-- The service role reads tokens to authenticate. It never changes them.
-- The admin role gets write access in M7.
-- V2 grants SELECT and INSERT by default, so remove INSERT for this table.
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON api_tokens FROM sbs_service;
