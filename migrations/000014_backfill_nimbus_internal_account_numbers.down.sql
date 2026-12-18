DELETE FROM wallet_account_numbers
WHERE account_type = 'internal'
  AND metadata->>'provisioning_source' = 'legacy_wallet_backfill';
