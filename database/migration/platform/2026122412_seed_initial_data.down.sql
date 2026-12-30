DELETE FROM public.payment_method_configs WHERE code IN (
    'SP', 'SQ',
    'BR', 'M2', 'I1', 'BV', 'DM', 'BT', 'B1', 'NC', 'S1', 'VA', 'AG', 'A1',
    'DA', 'LA', 'FT'
);
DELETE FROM public.payment_groups WHERE id IN (
    '01a2af83-da99-700e-8b1a-100000000001',
    '01a2af83-da99-700f-8b1a-100000000002'
);
DELETE FROM public.plans WHERE id IN (
    '01a2af83-da99-7002-a134-baf01f60139d',
    '01a2af83-da99-7003-a0ea-cc0a86af4597',
    '01a2af83-da99-7004-90ab-cbb4e4be6eb0',
    '01a2af83-da99-7005-bd62-6f9dc028e701'
) OR product_id IN (
    SELECT id FROM public.products WHERE slug IN ('koda-api', 'koda-db', 'koda-term')
);
DELETE FROM public.products WHERE slug IN ('koda-api', 'koda-db', 'koda-term');
DELETE FROM public.admins WHERE email = 'tss@kodahq.cloud';
DO $$
BEGIN
    IF to_regclass('public.admin_roles') IS NOT NULL THEN
        DELETE FROM public.admin_roles WHERE slug IN ('superadmin', 'admin');
    END IF;
END $$;
