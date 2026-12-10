BEGIN;

CREATE OR REPLACE FUNCTION validate_ledger_entry_insert()
RETURNS TRIGGER AS $$
DECLARE
    transaction_status VARCHAR(20);
BEGIN
    SELECT status
    INTO transaction_status
    FROM ledger_transactions
    WHERE id = NEW.transaction_id
    FOR UPDATE;

    IF NOT FOUND THEN
        RAISE EXCEPTION
            'ledger transaction does not exist'
            USING ERRCODE = '23503';
    END IF;

    IF transaction_status <> 'pending' THEN
        RAISE EXCEPTION
            'entries can only be added to pending transactions'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

COMMIT;
