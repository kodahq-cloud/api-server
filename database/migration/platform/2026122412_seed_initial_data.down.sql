DELETE FROM public.plans WHERE id IN (
    '01a2af83-da99-7002-a134-baf01f60139d',
    '01a2af83-da99-7003-a0ea-cc0a86af4597',
    '01a2af83-da99-7004-90ab-cbb4e4be6eb0',
    '01a2af83-da99-7005-bd62-6f9dc028e701'
) OR product_id IN (
    '01a2af0c-3793-7e7b-aee3-e5075da3f014',
    '01a2af0f-9708-79c1-8d90-6ae0aee02222',
    '01a2af0c-116f-7b5d-8b6f-70a110670a7e'
);
DELETE FROM public.products WHERE id IN (
    '01a2af0c-3793-7e7b-aee3-e5075da3f014',
    '01a2af0f-9708-79c1-8d90-6ae0aee02222',
    '01a2af0c-116f-7b5d-8b6f-70a110670a7e'
);
DELETE FROM public.admins WHERE email = 'tss@kodahq.cloud';
