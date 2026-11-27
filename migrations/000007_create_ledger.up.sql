CREATE TABLE ledger_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    wallet_id UUID NULL,
    code VARCHAR(100) NULL,
    account_type VARCHAR(20) NOT NULL,
    currency VARCHAR(3) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_ledger_accounts_wallet
        FOREIGN KEY (wallet_id)
        REFERENCES wallets(id)
        ON DELETE RESTRICT,

    CONSTRAINT uq_ledger_accounts_wallet
        UNIQUE (wallet_id),

    CONSTRAINT uq_ledger_accounts_code
        UNIQUE (code),

    CONSTRAINT chk_ledger_accounts_identity
        CHECK (
            (wallet_id IS NOT NULL AND code IS NULL)
            OR
            (wallet_id IS NULL AND code is NOT NULL)
        ),

    CONSTRAINT chk_ledger_accounts_type
        CHECK (
            account_type IN (
                'asset',
                'liability',
                'equity',
                'revenue',
                'expense'
            )
        ),

    CONSTRAINT chk_ledger_accounts_currency
        CHECK (currency ~ '^[A-Z]{3}$'),

    CONSTRAINT chk_ledger_accounts_status
        CHECK (status IN ('active', 'closed')),

    CONSTRAINT chk_ledger_wallet_liability
        CHECK (
            wallet_id IS NULL
            OR account_type = 'liability'
        )
);

CREATE TABLE ledger_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    idempotency_key VARCHAR(255) NOT NULL,
    transaction_type VARCHAR(50) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    reference VARCHAR(255) NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    posted_at TIMESTAMPTZ NULL,

    CONSTRAINT uk_ledger_transactions_idempotency
        UNIQUE (idempotency_key),

    CONSTRAINT chk_ledger_transactions_type
        CHECK (length(trim(transaction_type)) > 0),

    CONSTRAINT chk_ledger_transactions_status
        CHECK (status IN ('pending', 'posted', 'failed')),

    CONSTRAINT chk_ledger_transactions_posted_at
        CHECK (
            (status = 'posted' AND posted_at IS NOT NULL)
            OR
            (status <> 'posted' AND posted_at IS NULL)
        )
);

CREATE TABLE ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    transaction_id UUID NOT NULL,
    account_id UUID NOT NULL,

    direction VARCHAR(6) NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency VARCHAR(3) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_ledger_entries_transaction
        FOREIGN KEY (transaction_id)
        REFERENCES ledger_transactions(id)
        ON DELETE RESTRICT,

    CONSTRAINT fk_ledger_entries_account
        FOREIGN KEY (account_id)
        REFERENCES ledger_accounts(id)
        ON DELETE RESTRICT,

    CONSTRAINT chk_ledger_entries_direction
        CHECK (direction IN ('debit', 'credit')),

    CONSTRAINT chk_ledger_entries_amount
        CHECK (amount_minor > 0),

    CONSTRAINT chk_ledger_entries_currency
        CHECK (currency ~ '^[A-Z]{3}$')
);


CREATE INDEX idx_ledger_entries_transaction
    ON ledger_entries(transaction_id);

CREATE INDEX idx_ledger_entries_account
    ON ledger_entries(account_id);

CREATE INDEX idx_ledger_transactions_status
    ON ledger_transactions(status);

CREATE INDEX idx_ledger_transactions_created_at
    ON ledger_transactions(created_at);

-- Prevent changes to existing journal entries.
CREATE FUNCTION prevent_ledger_entry_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION
        'ledger entries are immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_ledger_entries_immutable
BEFORE UPDATE OR DELETE ON ledger_entries
FOR EACH ROW
EXECUTE FUNCTION prevent_ledger_entry_mutation();
