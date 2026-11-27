
BEGIN;

-- =========================================================
-- 1. Wallet and ledger account currency consistency
-- =========================================================

ALTER TABLE wallets
    ADD CONSTRAINT uq_wallets_id_currency
    UNIQUE (id, currency);

ALTER TABLE ledger_accounts
    ADD CONSTRAINT fk_ledger_accounts_wallet_currency
    FOREIGN KEY (wallet_id, currency)
    REFERENCES wallets (id, currency)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT;


-- =========================================================
-- 2. Ledger entry and account currency consistency
-- =========================================================

ALTER TABLE ledger_accounts
    ADD CONSTRAINT uq_ledger_accounts_id_currency
    UNIQUE (id, currency);

ALTER TABLE ledger_entries
    ADD CONSTRAINT fk_ledger_entries_account_currency
    FOREIGN KEY (account_id, currency)
    REFERENCES ledger_accounts (id, currency)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT;


-- =========================================================
-- 3. Prevent changes to ledger account identity
-- =========================================================

CREATE FUNCTION protect_ledger_account_identity()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.wallet_id IS DISTINCT FROM OLD.wallet_id
        OR NEW.code IS DISTINCT FROM OLD.code
        OR NEW.account_type IS DISTINCT FROM OLD.account_type
        OR NEW.currency IS DISTINCT FROM OLD.currency
        OR NEW.created_at IS DISTINCT FROM OLD.created_at
    THEN
        RAISE EXCEPTION
            'ledger account identity is immutable'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ledger_account_identity_immutable
BEFORE UPDATE ON ledger_accounts
FOR EACH ROW
EXECUTE FUNCTION protect_ledger_account_identity();


-- =========================================================
-- 4. Protect ledger transactions and validate posting
-- =========================================================

CREATE FUNCTION protect_ledger_transaction()
RETURNS TRIGGER AS $$
DECLARE
    entry_count BIGINT;
BEGIN
    -- Transactions must initially be created as pending.
    IF TG_OP = 'INSERT' THEN
        IF NEW.status <> 'pending' THEN
            RAISE EXCEPTION
                'ledger transactions must start as pending'
                USING ERRCODE = '23514';
        END IF;

        RETURN NEW;
    END IF;

    -- Financial transaction records cannot be deleted.
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION
            'ledger transactions cannot be deleted'
            USING ERRCODE = '23514';
    END IF;

    -- Posted and failed transactions are terminal.
    IF OLD.status IN ('posted', 'failed') THEN
        RAISE EXCEPTION
            'terminal ledger transactions are immutable'
            USING ERRCODE = '23514';
    END IF;

    -- Transaction identity cannot change.
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.idempotency_key IS DISTINCT FROM OLD.idempotency_key
        OR NEW.transaction_type IS DISTINCT FROM OLD.transaction_type
        OR NEW.reference IS DISTINCT FROM OLD.reference
        OR NEW.created_at IS DISTINCT FROM OLD.created_at
    THEN
        RAISE EXCEPTION
            'ledger transaction identity is immutable'
            USING ERRCODE = '23514';
    END IF;

    -- Validate all entries before allowing posting.
    IF NEW.status = 'posted' THEN

        SELECT COUNT(*)
        INTO entry_count
        FROM ledger_entries
        WHERE transaction_id = OLD.id;

        IF entry_count < 2 THEN
            RAISE EXCEPTION
                'ledger transaction requires at least two entries'
                USING ERRCODE = '23514';
        END IF;

        -- Debits and credits must balance independently
        -- for every currency involved in the transaction.
        IF EXISTS (
            SELECT currency
            FROM ledger_entries
            WHERE transaction_id = OLD.id
            GROUP BY currency
            HAVING SUM(
                CASE
                    WHEN direction = 'debit'
                        THEN amount_minor::NUMERIC
                    ELSE -amount_minor::NUMERIC
                END
            ) <> 0
        ) THEN
            RAISE EXCEPTION
                'ledger transaction is not balanced'
                USING ERRCODE = '23514';
        END IF;

    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ledger_transaction_protection
BEFORE INSERT OR UPDATE OR DELETE
ON ledger_transactions
FOR EACH ROW
EXECUTE FUNCTION protect_ledger_transaction();


-- =========================================================
-- 5. Allow entries only on pending transactions
-- =========================================================

CREATE FUNCTION validate_ledger_entry_insert()
RETURNS TRIGGER AS $$
DECLARE
    transaction_status VARCHAR(20);
BEGIN
    -- Lock the transaction row to serialize entry insertion
    -- against transaction posting.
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

CREATE TRIGGER trg_ledger_entry_insert_validation
BEFORE INSERT ON ledger_entries
FOR EACH ROW
EXECUTE FUNCTION validate_ledger_entry_insert();


-- =========================================================
-- 6. Validate existing posted transactions
-- =========================================================

DO $$
BEGIN
    IF EXISTS (
        SELECT t.id
        FROM ledger_transactions t
        LEFT JOIN ledger_entries e
            ON e.transaction_id = t.id
        WHERE t.status = 'posted'
        GROUP BY t.id
        HAVING COUNT(e.id) < 2
    ) THEN
        RAISE EXCEPTION
            'existing posted transaction has insufficient entries';
    END IF;

    IF EXISTS (
        SELECT e.transaction_id, e.currency
        FROM ledger_entries e
        JOIN ledger_transactions t
            ON t.id = e.transaction_id
        WHERE t.status = 'posted'
        GROUP BY e.transaction_id, e.currency
        HAVING SUM(
            CASE
                WHEN e.direction = 'debit'
                    THEN e.amount_minor::NUMERIC
                ELSE -e.amount_minor::NUMERIC
            END
        ) <> 0
    ) THEN
        RAISE EXCEPTION
            'existing posted transaction is not balanced';
    END IF;
END;
$$;

COMMIT;
