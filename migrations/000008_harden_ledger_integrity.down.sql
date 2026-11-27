
BEGIN;

DROP TRIGGER IF EXISTS
    trg_ledger_entry_insert_validation
    ON ledger_entries;

DROP FUNCTION IF EXISTS
    validate_ledger_entry_insert();

DROP TRIGGER IF EXISTS
    trg_ledger_transaction_protection
    ON ledger_transactions;

DROP FUNCTION IF EXISTS
    protect_ledger_transaction();

DROP TRIGGER IF EXISTS
    trg_ledger_account_identity_immutable
    ON ledger_accounts;

DROP FUNCTION IF EXISTS
    protect_ledger_account_identity();

ALTER TABLE ledger_entries
    DROP CONSTRAINT IF EXISTS
    fk_ledger_entries_account_currency;

ALTER TABLE ledger_accounts
    DROP CONSTRAINT IF EXISTS
    uq_ledger_accounts_id_currency;

ALTER TABLE ledger_accounts
    DROP CONSTRAINT IF EXISTS
    fk_ledger_accounts_wallet_currency;

ALTER TABLE wallets
    DROP CONSTRAINT IF EXISTS
    uq_wallets_id_currency;

COMMIT;
