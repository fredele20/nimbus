DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM ledger_entries AS e
        INNER JOIN ledger_accounts AS a
            ON a.id = e.account_id
        WHERE a.code IN (
            'SANDBOX_FUNDING_EXPENSE_NGN',
            'SANDBOX_FUNDING_EXPENSE_USD',
            'SANDBOX_FUNDING_EXPENSE_GBP',
            'SANDBOX_FUNDING_EXPENSE_EUR'
        )
    ) THEN
        RAISE EXCEPTION
            'cannot roll back sandbox funding accounts: ledger entries already exist';
    END IF;
END $$;

DELETE FROM ledger_account_balances
WHERE account_id IN (
    SELECT id
    FROM ledger_accounts
    WHERE code IN (
        'SANDBOX_FUNDING_EXPENSE_NGN',
        'SANDBOX_FUNDING_EXPENSE_USD',
        'SANDBOX_FUNDING_EXPENSE_GBP',
        'SANDBOX_FUNDING_EXPENSE_EUR'
    )
);

DELETE FROM ledger_accounts
WHERE code IN (
    'SANDBOX_FUNDING_EXPENSE_NGN',
    'SANDBOX_FUNDING_EXPENSE_USD',
    'SANDBOX_FUNDING_EXPENSE_GBP',
    'SANDBOX_FUNDING_EXPENSE_EUR'
);
