DELETE FROM financial_institutions
WHERE country_code = 'NG'
  AND code = 'NIMBUS'
  AND institution_type = 'internal_platform'
  AND NOT EXISTS (
      SELECT 1
      FROM wallet_account_numbers
      WHERE institution_id = financial_institutions.id
  );
