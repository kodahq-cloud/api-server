-- Seed default superadmin account
INSERT INTO public.admins (id, name, email, password, role, is_active, created_at, updated_at)
VALUES (
    '01a2af83-da99-7001-98ee-67411a199bf6',
    'Super Admin',
    'tss@kodahq.cloud',
    '$2b$10$SqwOMpXCQf9xxQt24JPLV.gJ2IhZGMuSI9MlN9Q3jjA3YdFz.dnmu',
    'superadmin',
    TRUE,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
)
ON CONFLICT (email) DO NOTHING;

-- Seed default Koda products
INSERT INTO public.products (id, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at)
VALUES
    ('01a2af0c-3793-7e7b-aee3-e5075da3f014', 'koda-api',  'Koda API',  'API client and collaborative testing platform', '/koda-api',  'active', FALSE, '["api","koda-api","koda_api"]'::jsonb,   1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af0f-9708-79c1-8d90-6ae0aee02222', 'koda-db',   'Koda DB',   'Multi-engine database client and query studio', '/koda-db',   'active', FALSE, '["db","koda-db","koda_db"]'::jsonb,      2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af0c-116f-7b5d-8b6f-70a110670a7e', 'koda-term', 'Koda Term', 'Terminal & SSH workspace with encrypted sync',  '/koda-term', 'active', TRUE,  '["term","koda-term","koda_term"]'::jsonb, 3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (id) DO UPDATE SET
    slug = EXCLUDED.slug,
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
        '01a2af0c-3793-7e7b-aee3-e5075da3f014',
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
        '01a2af0f-9708-79c1-8d90-6ae0aee02222',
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
        '01a2af0c-116f-7b5d-8b6f-70a110670a7e',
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
ON CONFLICT (id) DO UPDATE SET
    product_id = EXCLUDED.product_id,
    name = EXCLUDED.name,
    type = EXCLUDED.type,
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
    ('01a2af83-da99-7006-a583-9f74d98780c9', '01a2af83-da99-7002-a134-baf01f60139d', 'monthly', 30,  60000.00,   30000.00,  50.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-7007-b1f6-67ccc174e5ec', '01a2af83-da99-7002-a134-baf01f60139d', 'yearly',  365, 720000.00,  300000.00, 58.33, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- Koda DB Pro
    ('01a2af83-da99-7008-8e38-54bd0b97341b', '01a2af83-da99-7003-a0ea-cc0a86af4597', 'monthly', 30,  60000.00,   30000.00,  50.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-7009-9e0d-cae9ebbe0466', '01a2af83-da99-7003-a0ea-cc0a86af4597', 'yearly',  365, 720000.00,  300000.00, 58.33, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- Koda Term Pro
    ('01a2af83-da99-700a-ba3e-f432348f5009', '01a2af83-da99-7004-90ab-cbb4e4be6eb0', 'monthly', 30,  50000.00,   25000.00,  50.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-700b-8f96-33f2f141bee7', '01a2af83-da99-7004-90ab-cbb4e4be6eb0', 'yearly',  365, 600000.00,  250000.00, 58.33, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    -- All Product
    ('01a2af83-da99-700c-836b-d164de8170bb', '01a2af83-da99-7005-bd62-6f9dc028e701', 'monthly', 30,  200000.00,  70000.00,  65.00, 'IDR', TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('01a2af83-da99-700d-9582-7d180296ee1a', '01a2af83-da99-7005-bd62-6f9dc028e701', 'yearly',  365, 2400000.00, 700000.00, 70.83, 'IDR', TRUE, 2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (id) DO UPDATE SET
    plan_id = EXCLUDED.plan_id,
    billing_period = EXCLUDED.billing_period,
    duration_days = EXCLUDED.duration_days,
    original_price_per_seat = EXCLUDED.original_price_per_seat,
    discounted_price_per_seat = EXCLUDED.discounted_price_per_seat,
    discount_percentage = EXCLUDED.discount_percentage,
    currency = EXCLUDED.currency,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;
