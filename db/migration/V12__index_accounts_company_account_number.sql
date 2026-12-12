-- Lists the Accounts of one Company in account number order.
-- The API pages the list with a cursor on account_number.

CREATE INDEX accounts_company_id_account_number_idx
    ON accounts (company_id, account_number);

-- The composite index covers every query that uses company_id alone.
DROP INDEX accounts_company_id_idx;
