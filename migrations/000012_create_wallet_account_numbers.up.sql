-- Financial institutions are the directory of institutions associated
-- with wallet receiving accounts.
CREATE TABLE financial_institutions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(150) NOT NULL,
    code VARCHAR(30) NOT NULL,
    country_code VARCHAR(2) NOT NULL,
    institution_type VARCHAR(30) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_financial_institutions_country_code
        UNIQUE (country_code, code),

    CONSTRAINT chk_financial_institutions_country_code
        CHECK (country_code ~ '^[A-Z]{2}$'),

    CONSTRAINT chk_financial_institutions_type
        CHECK (
            institution_type IN (
                'bank',
                'microfinance_bank',
                'payment_service_bank',
                'internal_platform',
                'other'
            )
        ),

    CONSTRAINT chk_financial_institutions_status
        CHECK (status IN ('active', 'inactive'))
);

-- Required as the referenced key for the composite currency-aware FK below.
-- The existence check supports recovery from a partially applied migration.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'uq_wallets_id_currency'
          AND conrelid = 'wallets'::regclass
          AND contype = 'u'
    ) THEN
        ALTER TABLE wallets
            ADD CONSTRAINT uq_wallets_id_currency UNIQUE (id, currency);
    END IF;
END
$$;

CREATE TABLE wallet_account_numbers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    wallet_id UUID NOT NULL,
    institution_id UUID NOT NULL,

    account_number VARCHAR(34) NOT NULL,
    account_name VARCHAR(150) NOT NULL,
    currency VARCHAR(3) NOT NULL,

    account_type VARCHAR(20) NOT NULL DEFAULT 'virtual',
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,

    -- The institution is the bank/network associated with the account.
    -- The provider is the company or service that provisions/manages it.
    provider_name VARCHAR(150),
    provider_code VARCHAR(50),
    provider_reference VARCHAR(150),

    verified_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_wallet_account_numbers_wallet_currency
        FOREIGN KEY (wallet_id, currency)
        REFERENCES wallets (id, currency)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT fk_wallet_account_numbers_institution
        FOREIGN KEY (institution_id)
        REFERENCES financial_institutions (id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CONSTRAINT uq_wallet_account_numbers_institution_number
        UNIQUE (institution_id, account_number),

    CONSTRAINT chk_wallet_account_numbers_number
        CHECK (length(trim(account_number)) BETWEEN 1 AND 34),

    CONSTRAINT chk_wallet_account_numbers_name
        CHECK (length(trim(account_name)) BETWEEN 1 AND 150),

    CONSTRAINT chk_wallet_account_numbers_currency
        CHECK (currency ~ '^[A-Z]{3}$'),

    CONSTRAINT chk_wallet_account_numbers_type
        CHECK (account_type IN ('internal', 'virtual')),

    CONSTRAINT chk_wallet_account_numbers_status
        CHECK (
            status IN (
                'pending',
                'active',
                'suspended',
                'revoked'
            )
        ),

    CONSTRAINT chk_wallet_account_numbers_metadata
        CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX idx_wallet_account_numbers_wallet
    ON wallet_account_numbers (wallet_id);

CREATE INDEX idx_wallet_account_numbers_institution
    ON wallet_account_numbers (institution_id);

CREATE INDEX idx_wallet_account_numbers_status
    ON wallet_account_numbers (status);

CREATE UNIQUE INDEX uq_wallet_account_numbers_primary
    ON wallet_account_numbers (wallet_id)
    WHERE is_primary = TRUE AND status = 'active';
