BEGIN;

CREATE TABLE ledger_reconciliation_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status VARCHAR(20) NOT NULL DEFAULT 'running',
    trigger_type VARCHAR(20) NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    accounts_checked BIGINT NOT NULL DEFAULT 0,
    transactions_checked BIGINT NOT NULL DEFAULT 0,
    account_discrepancy_count BIGINT NOT NULL DEFAULT 0,
    transaction_discrepancy_count BIGINT NOT NULL DEFAULT 0,
    failure_reason TEXT,

    CONSTRAINT chk_reconciliation_runs_status
        CHECK (
            status IN (
                'running',
                'consistent',
                'inconsistent',
                'failed',
                'abandoned'
            )
        ),

    CONSTRAINT chk_reconciliation_runs_trigger
        CHECK (
            trigger_type IN ('scheduled', 'manual')
        ),

    CONSTRAINT chk_reconciliation_runs_counts
        CHECK (
            accounts_checked >= 0
            AND transactions_checked >= 0
            AND account_discrepancy_count >= 0
            AND transaction_discrepancy_count >= 0
        ),

    CONSTRAINT chk_reconciliation_runs_completion
        CHECK (
            (
                status = 'running'
                AND completed_at IS NULL
            )
            OR
            (
                status <> 'running'
                AND completed_at IS NOT NULL
                AND completed_at >= started_at
            )
        ),

    CONSTRAINT chk_reconciliation_runs_result
        CHECK (
            (
                status IN ('running', 'failed', 'abandoned')
                AND accounts_checked = 0
                AND transactions_checked = 0
                AND account_discrepancy_count = 0
                AND transaction_discrepancy_count = 0
            )
            OR
            (
                status = 'consistent'
                AND account_discrepancy_count = 0
                AND transaction_discrepancy_count = 0
            )
            OR
            (
                status = 'inconsistent'
                AND (
                    account_discrepancy_count > 0
                    OR transaction_discrepancy_count > 0
                )
            )
        ),

    CONSTRAINT chk_reconciliation_runs_failure_reason
        CHECK (
            (
                status IN ('failed', 'abandoned')
                AND failure_reason IS NOT NULL
                AND LENGTH(TRIM(failure_reason)) > 0
            )
            OR
            (
                status NOT IN ('failed', 'abandoned')
                AND failure_reason IS NULL
            )
        )
);

CREATE INDEX idx_reconciliation_runs_started_at
    ON ledger_reconciliation_runs (started_at DESC);

CREATE INDEX idx_reconciliation_runs_status_started_at
    ON ledger_reconciliation_runs (
        status,
        started_at DESC
    );


CREATE TABLE ledger_reconciliation_discrepancies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL,
    account_id UUID,
    transaction_id UUID,
    issue_type VARCHAR(40) NOT NULL,
    currency VARCHAR(3),
    expected_debit_minor NUMERIC,
    actual_debit_minor NUMERIC,
    expected_credit_minor NUMERIC,
    actual_credit_minor NUMERIC,
    entry_count BIGINT,
    debit_total_minor NUMERIC,
    credit_total_minor NUMERIC,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_reconciliation_discrepancies_run
        FOREIGN KEY (run_id)
        REFERENCES ledger_reconciliation_runs (id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_reconciliation_discrepancies_identity
        CHECK (
            (
                account_id IS NOT NULL
                AND transaction_id IS NULL
            )
            OR
            (
                account_id IS NULL
                AND transaction_id IS NOT NULL
            )
        ),

    CONSTRAINT chk_reconciliation_discrepancies_issue_type
        CHECK (
            (
                account_id IS NOT NULL
                AND issue_type IN (
                    'missing_balance',
                    'debit_mismatch',
                    'credit_mismatch'
                )
            )
            OR
            (
                transaction_id IS NOT NULL
                AND issue_type IN (
                    'insufficient_entries',
                    'unbalanced_transaction'
                )
            )
        ),

    CONSTRAINT chk_reconciliation_discrepancies_currency
        CHECK (
            (
                issue_type = 'insufficient_entries'
                AND currency IS NULL
            )
            OR
            (
                issue_type <> 'insufficient_entries'
                AND currency IS NOT NULL
                AND currency ~ '^[A-Z]{3}$'
            )
        ),

    CONSTRAINT chk_reconciliation_discrepancies_amounts
        CHECK (
            (
                expected_debit_minor IS NULL
                OR (
                    expected_debit_minor >= 0
                    AND expected_debit_minor = TRUNC(expected_debit_minor)
                    AND expected_debit_minor < 'Infinity'::NUMERIC
                )
            )
            AND
            (
                actual_debit_minor IS NULL
                OR (
                    actual_debit_minor >= 0
                    AND actual_debit_minor = TRUNC(actual_debit_minor)
                    AND actual_debit_minor < 'Infinity'::NUMERIC
                )
            )
            AND
            (
                expected_credit_minor IS NULL
                OR (
                    expected_credit_minor >= 0
                    AND expected_credit_minor = TRUNC(expected_credit_minor)
                    AND expected_credit_minor < 'Infinity'::NUMERIC
                )
            )
            AND
            (
                actual_credit_minor IS NULL
                OR (
                    actual_credit_minor >= 0
                    AND actual_credit_minor = TRUNC(actual_credit_minor)
                    AND actual_credit_minor < 'Infinity'::NUMERIC
                )
            )
            AND
            (
                debit_total_minor IS NULL
                OR (
                    debit_total_minor >= 0
                    AND debit_total_minor = TRUNC(debit_total_minor)
                    AND debit_total_minor < 'Infinity'::NUMERIC
                )
            )
            AND
            (
                credit_total_minor IS NULL
                OR (
                    credit_total_minor >= 0
                    AND credit_total_minor = TRUNC(credit_total_minor)
                    AND credit_total_minor < 'Infinity'::NUMERIC
                )
            )
            AND
            (
                entry_count IS NULL
                OR entry_count >= 0
            )
        ),

    CONSTRAINT chk_reconciliation_discrepancies_details
        CHECK (
            (
                account_id IS NOT NULL

                AND expected_debit_minor IS NOT NULL
                AND expected_credit_minor IS NOT NULL

                AND entry_count IS NULL
                AND debit_total_minor IS NULL
                AND credit_total_minor IS NULL

                AND (
                    (
                        issue_type = 'missing_balance'
                        AND actual_debit_minor IS NULL
                        AND actual_credit_minor IS NULL
                    )
                    OR
                    (
                        issue_type = 'debit_mismatch'
                        AND actual_debit_minor IS NOT NULL
                        AND actual_credit_minor IS NOT NULL
                        AND expected_debit_minor <> actual_debit_minor
                    )
                    OR
                    (
                        issue_type = 'credit_mismatch'
                        AND actual_debit_minor IS NOT NULL
                        AND actual_credit_minor IS NOT NULL
                        AND expected_credit_minor <> actual_credit_minor
                    )
                )
            )
            OR
            (
                transaction_id IS NOT NULL

                AND expected_debit_minor IS NULL
                AND actual_debit_minor IS NULL
                AND expected_credit_minor IS NULL
                AND actual_credit_minor IS NULL

                AND entry_count IS NOT NULL
                AND debit_total_minor IS NOT NULL
                AND credit_total_minor IS NOT NULL

                AND (
                    (
                        issue_type = 'insufficient_entries'
                        AND entry_count < 2
                    )
                    OR
                    (
                        issue_type = 'unbalanced_transaction'
                        AND debit_total_minor <> credit_total_minor
                    )
                )
            )
        )
);

CREATE INDEX idx_reconciliation_discrepancies_run
    ON ledger_reconciliation_discrepancies (run_id);

CREATE INDEX idx_reconciliation_discrepancies_account
    ON ledger_reconciliation_discrepancies (account_id)
    WHERE account_id IS NOT NULL;

CREATE INDEX idx_reconciliation_discrepancies_transaction
    ON ledger_reconciliation_discrepancies (transaction_id)
    WHERE transaction_id IS NOT NULL;

CREATE UNIQUE INDEX uq_reconciliation_account_issue
    ON ledger_reconciliation_discrepancies (
        run_id,
        account_id,
        issue_type
    )
    WHERE account_id IS NOT NULL;

CREATE UNIQUE INDEX uq_reconciliation_transaction_issue
    ON ledger_reconciliation_discrepancies (
        run_id,
        transaction_id,
        issue_type,
        COALESCE(currency, '')
    )
    WHERE transaction_id IS NOT NULL;

COMMIT;
