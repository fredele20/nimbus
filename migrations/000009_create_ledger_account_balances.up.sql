
BEGIN;

-- Prevent concurrent account creation and ledger posting
-- while the balance projection is initialized.
LOCK TABLE ledger_accounts, ledger_transactions, ledger_entries
    IN SHARE ROW EXCLUSIVE MODE;

CREATE TABLE ledger_account_balances (
    account_id UUID PRIMARY KEY,

    debit_total_minor NUMERIC(38, 0) NOT NULL DEFAULT 0,
    credit_total_minor NUMERIC(38, 0) NOT NULL DEFAULT 0,

    version BIGINT NOT NULL DEFAULT 0,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_ledger_account_balances_account
        FOREIGN KEY (account_id)
        REFERENCES ledger_accounts(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_ledger_account_balances_debit
        CHECK (debit_total_minor >= 0),

    CONSTRAINT chk_ledger_account_balances_credit
        CHECK (credit_total_minor >= 0),

    CONSTRAINT chk_ledger_account_balances_version
        CHECK (version >= 0)
);


-- =========================================================
-- 1. Initialize balances for existing ledger accounts
-- =========================================================

INSERT INTO ledger_account_balances (
    account_id,
    debit_total_minor,
    credit_total_minor
)
SELECT
    a.id,

    COALESCE(
        SUM(e.amount_minor) FILTER (
            WHERE e.direction = 'debit'
            AND t.status = 'posted'
        ),
        0
    ),

    COALESCE(
        SUM(e.amount_minor) FILTER (
            WHERE e.direction = 'credit'
            AND t.status = 'posted'
        ),
        0
    )

FROM ledger_accounts a

LEFT JOIN ledger_entries e
    ON e.account_id = a.id

LEFT JOIN ledger_transactions t
    ON t.id = e.transaction_id

GROUP BY a.id;


-- =========================================================
-- 2. Automatically initialize new ledger account balances
-- =========================================================

CREATE FUNCTION initialize_ledger_account_balance()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO ledger_account_balances (
        account_id
    )
    VALUES (
        NEW.id
    );

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_initialize_ledger_account_balance
AFTER INSERT ON ledger_accounts
FOR EACH ROW
EXECUTE FUNCTION initialize_ledger_account_balance();


-- =========================================================
-- 3. Update balances when a transaction is posted
-- =========================================================

CREATE FUNCTION apply_posted_ledger_transaction_balances()
RETURNS TRIGGER AS $$
DECLARE
    account_delta RECORD;
BEGIN
    FOR account_delta IN
        SELECT
            account_id,

            COALESCE(
                SUM(amount_minor) FILTER (
                    WHERE direction = 'debit'
                ),
                0
            ) AS debit_delta,

            COALESCE(
                SUM(amount_minor) FILTER (
                    WHERE direction = 'credit'
                ),
                0
            ) AS credit_delta

        FROM ledger_entries

        WHERE transaction_id = NEW.id

        GROUP BY account_id

        ORDER BY account_id

    LOOP

        UPDATE ledger_account_balances
        SET
            debit_total_minor =
                debit_total_minor + account_delta.debit_delta,

            credit_total_minor =
                credit_total_minor + account_delta.credit_delta,

            version = version + 1,

            updated_at = NOW()

        WHERE account_id = account_delta.account_id;

        IF NOT FOUND THEN
            RAISE EXCEPTION
                'balance projection missing for account %',
                account_delta.account_id
                USING ERRCODE = '23514';
        END IF;

    END LOOP;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_apply_posted_ledger_transaction_balances
AFTER UPDATE OF status ON ledger_transactions
FOR EACH ROW
WHEN (
    OLD.status = 'pending'
    AND NEW.status = 'posted'
)
EXECUTE FUNCTION apply_posted_ledger_transaction_balances();

COMMIT;
