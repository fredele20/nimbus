DO $$
DECLARE
    v_institution_id UUID;
    v_wallet RECORD;
    v_account_number VARCHAR(10);
    v_account_name VARCHAR(150);
    v_is_primary BOOLEAN;
    v_attempt INTEGER;
BEGIN
    SELECT id
    INTO v_institution_id
    FROM financial_institutions
    WHERE country_code = 'NG'
      AND code = 'NIMBUS'
      AND institution_type = 'internal_platform'
      AND status = 'active';

    IF v_institution_id IS NULL THEN
        RAISE EXCEPTION
            'Active Nimbus internal financial institution not found';
    END IF;

    FOR v_wallet IN
        SELECT
            w.id,
            w.currency,
            u.first_name,
            u.last_name
        FROM wallets w
        JOIN users u ON u.id = w.user_id
        WHERE w.deleted_at IS NULL
          AND w.status <> 'closed'
          AND NOT EXISTS (
              SELECT 1
              FROM wallet_account_numbers wan
              WHERE wan.wallet_id = w.id
                AND wan.institution_id = v_institution_id
                AND wan.account_type = 'internal'
          )
        ORDER BY w.created_at, w.id
    LOOP
        v_account_name := LEFT(
            BTRIM(
                CONCAT_WS(
                    ' ',
                    v_wallet.first_name,
                    v_wallet.last_name
                )
            ),
            150
        );

        IF v_account_name = '' THEN
            RAISE EXCEPTION
                'Wallet % has no valid account name',
                v_wallet.id;
        END IF;

        -- Preserve an existing active primary account number.
        SELECT NOT EXISTS (
            SELECT 1
            FROM wallet_account_numbers
            WHERE wallet_id = v_wallet.id
              AND is_primary = TRUE
              AND status = 'active'
        )
        INTO v_is_primary;

        -- Retry if the generated number already exists.
        FOR v_attempt IN 1..100 LOOP
            v_account_number := LPAD(
                FLOOR(RANDOM() * 10000000000)::BIGINT::TEXT,
                10,
                '0'
            );

            BEGIN
                INSERT INTO wallet_account_numbers (
                    wallet_id,
                    institution_id,
                    account_number,
                    account_name,
                    currency,
                    account_type,
                    status,
                    is_primary,
                    metadata
                )
                VALUES (
                    v_wallet.id,
                    v_institution_id,
                    v_account_number,
                    v_account_name,
                    v_wallet.currency,
                    'internal',
                    'active',
                    v_is_primary,
                    '{"provisioning_source":"legacy_wallet_backfill"}'::JSONB
                );

                EXIT;

            EXCEPTION
                WHEN unique_violation THEN
                    IF v_attempt = 100 THEN
                        RAISE EXCEPTION
                            'Could not generate a unique account number for wallet %',
                            v_wallet.id;
                    END IF;
            END;
        END LOOP;
    END LOOP;
END;
$$;
