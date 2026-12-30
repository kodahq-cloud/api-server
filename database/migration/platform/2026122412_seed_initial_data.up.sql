-- Seed default admin roles
INSERT INTO public.admin_roles (id, name, slug, description, permissions, is_system, created_at, updated_at)
VALUES
    (
        '00000000-0000-4000-8000-000000000001',
        'Super Admin',
        'superadmin',
        'Full unrestricted access to all admin modules and security settings.',
        '["*"]'::jsonb,
        TRUE,
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ),
    (
        '00000000-0000-4000-8000-000000000002',
        'Admin',
        'admin',
        'Standard administrator access to operational modules (excludes Administrator & Role management).',
        '["dashboard","users","products","plans","vouchers","payments","invoices","feedbacks","releases","blog","utils"]'::jsonb,
        TRUE,
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    )
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    permissions = EXCLUDED.permissions,
    is_system = EXCLUDED.is_system,
    updated_at = CURRENT_TIMESTAMP;

-- Seed default superadmin account
INSERT INTO public.admins (id, name, email, password, role, role_id, is_active, created_at, updated_at)
VALUES (
    '01a2af83-da99-7001-98ee-67411a199bf6',
    'Super Admin',
    'tss@kodahq.cloud',
    '$2b$10$SqwOMpXCQf9xxQt24JPLV.gJ2IhZGMuSI9MlN9Q3jjA3YdFz.dnmu',
    'superadmin',
    (SELECT id FROM public.admin_roles WHERE slug = 'superadmin'),
    TRUE,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
)
ON CONFLICT (email) DO UPDATE SET
    role_id = COALESCE(public.admins.role_id, EXCLUDED.role_id),
    updated_at = CURRENT_TIMESTAMP;

-- Seed default Koda products
INSERT INTO public.products (id, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at)
VALUES
    ('01a2af0c-3793-7e7b-aee3-e5075da3f014', 'koda-api',  'Koda API',  'API client and collaborative testing platform', '/koda-api',  'active', FALSE, '["api","koda-api","koda_api"]'::jsonb,   1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af0f-9708-79c1-8d90-6ae0aee02222', 'koda-db',   'Koda DB',   'Multi-engine database client and query studio', '/koda-db',   'active', FALSE, '["db","koda-db","koda_db"]'::jsonb,      2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af0c-116f-7b5d-8b6f-70a110670a7e', 'koda-term', 'Koda Term', 'Terminal & SSH workspace with encrypted sync',  '/koda-term', 'active', TRUE,  '["term","koda-term","koda_term"]'::jsonb, 3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    path = EXCLUDED.path,
    aliases = EXCLUDED.aliases,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

-- Seed default plans
INSERT INTO public.plans (id, product_id, name, type, min_seats, max_seats, included_seats, features, is_active, sort_order, created_at, updated_at)
VALUES
    (
        '01a2af83-da99-7002-a134-baf01f60139d',
        (SELECT id FROM public.products WHERE slug = 'koda-api'),
        'Koda API Pro',
        'pro',
        1,
        100,
        1,
        '["Unlimited Team Members","High-speed Cloud Sync","Granular Role-based Access Controls","Client-side End-to-End Encryption","Priority Email & Community Support"]'::jsonb,
        TRUE,
        1,
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ),
    (
        '01a2af83-da99-7003-a0ea-cc0a86af4597',
        (SELECT id FROM public.products WHERE slug = 'koda-db'),
        'Koda DB Pro',
        'pro',
        1,
        100,
        1,
        '["Unlimited Team Members","High-speed Cloud Sync","Granular Role-based Access Controls","Client-side End-to-End Encryption","Priority Email & Community Support"]'::jsonb,
        TRUE,
        1,
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ),
    (
        '01a2af83-da99-7004-90ab-cbb4e4be6eb0',
        (SELECT id FROM public.products WHERE slug = 'koda-term'),
        'Koda Term Pro',
        'pro',
        1,
        100,
        1,
        '["Unlimited Team Members","High-speed Cloud Sync","Granular Role-based Access Controls","Client-side End-to-End Encryption","Priority Email & Community Support"]'::jsonb,
        TRUE,
        1,
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    ),
    (
        '01a2af83-da99-7005-bd62-6f9dc028e701',
        NULL,
        'All Product',
        'all',
        1,
        100,
        1,
        '["Access to Koda API, Koda DB, and Koda Term","Unlimited Team Members","High-speed Cloud Sync","Granular Role-based Access Controls","Client-side End-to-End Encryption","Priority Email & Community Support"]'::jsonb,
        TRUE,
        1,
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    )
ON CONFLICT (COALESCE(product_id::text, ''), type) DO UPDATE SET
    name = EXCLUDED.name,
    min_seats = EXCLUDED.min_seats,
    max_seats = EXCLUDED.max_seats,
    included_seats = EXCLUDED.included_seats,
    features = EXCLUDED.features,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

-- Seed default plan pricings
INSERT INTO public.plan_pricings (id, plan_id, billing_period, duration_days, original_price_per_seat, discounted_price_per_seat, discount_percentage, currency, is_active, sort_order, created_at, updated_at)
VALUES
    -- Koda API Pro
    ('01a2af83-da99-7006-a583-9f74d98780c9', (SELECT id FROM public.plans WHERE product_id = (SELECT id FROM public.products WHERE slug = 'koda-api') AND type = 'pro' LIMIT 1), 'monthly', 30,  60000.00,   30000.00,  50.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-7007-b1f6-67ccc174e5ec', (SELECT id FROM public.plans WHERE product_id = (SELECT id FROM public.products WHERE slug = 'koda-api') AND type = 'pro' LIMIT 1), 'yearly',  365, 720000.00,  300000.00, 58.33, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- Koda DB Pro
    ('01a2af83-da99-7008-8e38-54bd0b97341b', (SELECT id FROM public.plans WHERE product_id = (SELECT id FROM public.products WHERE slug = 'koda-db') AND type = 'pro' LIMIT 1), 'monthly', 30,  60000.00,   30000.00,  50.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-7009-9e0d-cae9ebbe0466', (SELECT id FROM public.plans WHERE product_id = (SELECT id FROM public.products WHERE slug = 'koda-db') AND type = 'pro' LIMIT 1), 'yearly',  365, 720000.00,  300000.00, 58.33, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- Koda Term Pro
    ('01a2af83-da99-700a-ba3e-f432348f5009', (SELECT id FROM public.plans WHERE product_id = (SELECT id FROM public.products WHERE slug = 'koda-term') AND type = 'pro' LIMIT 1), 'monthly', 30,  50000.00,   25000.00,  50.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-700b-8f96-33f2f141bee7', (SELECT id FROM public.plans WHERE product_id = (SELECT id FROM public.products WHERE slug = 'koda-term') AND type = 'pro' LIMIT 1), 'yearly',  365, 600000.00,  250000.00, 58.33, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- All Product
    ('01a2af83-da99-700c-836b-d164de8170bb', (SELECT id FROM public.plans WHERE product_id IS NULL AND type = 'all' LIMIT 1), 'monthly', 30,  200000.00,  70000.00,  65.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-700d-9582-7d180296ee1a', (SELECT id FROM public.plans WHERE product_id IS NULL AND type = 'all' LIMIT 1), 'yearly',  365, 2400000.00, 700000.00, 70.83, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (plan_id, billing_period) DO UPDATE SET
    duration_days = EXCLUDED.duration_days,
    original_price_per_seat = EXCLUDED.original_price_per_seat,
    discounted_price_per_seat = EXCLUDED.discounted_price_per_seat,
    discount_percentage = EXCLUDED.discount_percentage,
    currency = EXCLUDED.currency,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

-- Seed default payment groups
INSERT INTO public.payment_groups (id, name, sort_order, created_at, updated_at)
VALUES
    ('01a2af83-da99-700e-8b1a-100000000001', 'Qris',            1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-700f-8b1a-100000000002', 'Virtual Account', 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

-- Seed default payment method configs
INSERT INTO public.payment_method_configs (code, provider, name, group_id, is_enabled, min_amount, sort_order, created_at, updated_at)
VALUES
    -- Qris
    ('SP', 'duitku', 'SHOPEEPAY QRIS',  '01a2af83-da99-700e-8b1a-100000000001', TRUE, 0,      1,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('SQ', 'duitku', 'NUSAPAY QRIS',    '01a2af83-da99-700e-8b1a-100000000001', TRUE, 0,      2,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- Virtual Account
    ('BR', 'duitku', 'BRI VA',          '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 1,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('M2', 'duitku', 'MANDIRI VA H2H',  '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 2,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('I1', 'duitku', 'BNI VA',          '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 3,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('BV', 'duitku', 'BSI VA',          '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 4,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('DM', 'duitku', 'DANAMON VA H2H',  '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 5,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('BT', 'duitku', 'PERMATA VA',      '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 6,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('B1', 'duitku', 'CIMB NIAGA VA',   '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 7,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('NC', 'duitku', 'BNC VA',          '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 8,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('S1', 'duitku', 'SAMPOERNA VA',    '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 9,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('VA', 'duitku', 'MAYBANK VA',      '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 10, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('AG', 'duitku', 'ARTHA GRAHA VA',  '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 11, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('A1', 'duitku', 'ATM BERSAMA VA',  '01a2af83-da99-700f-8b1a-100000000002', TRUE, 500000, 12, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- Other (Ungrouped, disabled by default)
    ('DA', 'duitku', 'DANA',            NULL,                                   FALSE, 0,     1,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('LA', 'duitku', 'LINKAJA APP PCT', NULL,                                   FALSE, 0,     2,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('FT', 'duitku', 'RETAIL',          NULL,                                   FALSE, 0,     3,  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (code) DO UPDATE SET
    provider = EXCLUDED.provider,
    name = EXCLUDED.name,
    group_id = EXCLUDED.group_id,
    is_enabled = EXCLUDED.is_enabled,
    min_amount = EXCLUDED.min_amount,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;
