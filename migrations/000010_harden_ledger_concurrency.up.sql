BEGIN;

CREATE OR REPLACE FUNCTION validate_ledger_entry_insert()
RETURNS TRIGGER AS $$
DECLARE
    transaction_status VARCHAR(20);
BEGIN
    UPDATE ledger_transactions
    SET status = status
    WHERE id = NEW.transaction_id
      AND status = 'pending'
    RETURNING status INTO transaction_status;

    IF NOT FOUND THEN
        SELECT status
        INTO transaction_status
        FROM ledger_transactions
        WHERE id = NEW.transaction_id;

        IF NOT FOUND THEN
            RAISE EXCEPTION
                'ledger transaction does not exist'
                USING ERRCODE = '23503';
        END IF;

        RAISE EXCEPTION
            'entries can only be added to pending transactions'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

COMMIT;
