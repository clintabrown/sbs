-- A Book transfer must have exactly one debit and one credit.
-- The debit is on the sending Account and the credit is on the receiving Account.
-- Both entries have the Book transfer amount.

CREATE FUNCTION assert_book_transfer_ledger(transfer_id uuid)
RETURNS void
LANGUAGE plpgsql
AS $$
DECLARE
    entry_count   integer;
    valid_credits integer;
    valid_debits  integer;
BEGIN
    SELECT count(entry.id),
           count(*) FILTER (
               WHERE entry.side = 'debit'
                 AND entry.account_id = transfer.from_account_id
                 AND entry.amount_cents = transfer.amount_cents
           ),
           count(*) FILTER (
               WHERE entry.side = 'credit'
                 AND entry.account_id = transfer.to_account_id
                 AND entry.amount_cents = transfer.amount_cents
           )
    INTO entry_count, valid_debits, valid_credits
    FROM book_transfers transfer
    LEFT JOIN ledger_entries entry ON entry.book_transfer_id = transfer.id
    WHERE transfer.id = transfer_id;

    IF entry_count <> 2 OR valid_debits <> 1 OR valid_credits <> 1 THEN
        RAISE EXCEPTION
            'book transfer % has % ledger entries, % valid debits and % valid credits',
            transfer_id, entry_count, valid_debits, valid_credits
            USING ERRCODE = '23514';
    END IF;
END;
$$;

COMMENT ON FUNCTION assert_book_transfer_ledger(uuid)
    IS 'Raises when a Book transfer has no matching debit and credit.';

-- The trigger function checks the Book transfer of a changed row.
-- A Book transfer insert is checked after its Ledger entries are inserted.
-- A Ledger change is checked for the old and the new Book transfer.
CREATE FUNCTION check_book_transfer_ledger()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_TABLE_NAME = 'book_transfers' THEN
        PERFORM assert_book_transfer_ledger(NEW.id);
        RETURN NULL;
    END IF;

    -- An Opening balance entry has no Book transfer, so there is nothing to check.
    IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.book_transfer_id IS NOT NULL THEN
        PERFORM assert_book_transfer_ledger(OLD.book_transfer_id);
    END IF;

    IF TG_OP = 'UPDATE'
        AND NEW.book_transfer_id IS DISTINCT FROM OLD.book_transfer_id
        AND NEW.book_transfer_id IS NOT NULL THEN
        PERFORM assert_book_transfer_ledger(NEW.book_transfer_id);
    END IF;

    RETURN NULL;
END;
$$;

COMMENT ON FUNCTION check_book_transfer_ledger()
    IS 'Checks the ledger invariant for a changed Book transfer row.';

-- The checks run at commit, after all rows of a transaction are written.
CREATE CONSTRAINT TRIGGER book_transfers_ledger_check
AFTER INSERT OR UPDATE ON book_transfers
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION check_book_transfer_ledger();

CREATE CONSTRAINT TRIGGER ledger_entries_ledger_check
AFTER UPDATE OR DELETE ON ledger_entries
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION check_book_transfer_ledger();

-- Existing rows must satisfy the invariant before the triggers protect new rows.
DO $$
DECLARE
    transfer_id uuid;
BEGIN
    FOR transfer_id IN SELECT id FROM book_transfers LOOP
        PERFORM assert_book_transfer_ledger(transfer_id);
    END LOOP;
END;
$$;
