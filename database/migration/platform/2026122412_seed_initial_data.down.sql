DELETE FROM public.plans WHERE id IN (
    '01a2af83-da99-7002-a134-baf01f60139d',
    '01a2af83-da99-7003-a0ea-cc0a86af4597',
    '01a2af83-da99-7004-90ab-cbb4e4be6eb0',
    '01a2af83-da99-7005-bd62-6f9dc028e701'
) OR product_id IN ('api', 'db', 'term');
DELETE FROM public.products WHERE code IN ('api', 'db', 'term');
DELETE FROM public.admins WHERE email = 'tss@kodahq.cloud';
