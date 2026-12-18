INSERT INTO financial_institutions (
    name,
    code,
    country_code,
    institution_type,
    status
)
VALUES (
    'Nimbus',
    'NIMBUS',
    'NG',
    'internal_platform',
    'active'
)
ON CONFLICT (country_code, code) DO NOTHING;
