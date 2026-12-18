DROP TABLE IF EXISTS wallet_account_numbers;

DROP TABLE IF EXISTS financial_institutions;

ALTER TABLE wallets
    DROP CONSTRAINT IF EXISTS uq_wallets_id_currency;
