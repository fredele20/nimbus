BEGIN;

DROP TRIGGER IF EXISTS
    trg_apply_posted_ledger_transaction_balances
    ON ledger_transactions;

DROP FUNCTION IF EXISTS
    apply_posted_ledger_transaction_balances();

DROP TRIGGER IF EXISTS
    trg_initialize_ledger_account_balance
    ON ledger_accounts;

DROP FUNCTION IF EXISTS
    initialize_ledger_account_balance();

DROP TABLE IF EXISTS ledger_account_balances;

COMMIT;
