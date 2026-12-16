-- Idempotent catch-up migration: ensure plans.product, plans_product_type_key,
-- and Koda DB Free/Pro plans + pricings exist even if 2026091601 was skipped
-- or modified after 2026091701 was already applied.

ALTER TABLE plans
    ADD COLUMN IF NOT EXISTS product VARCHAR(20) NOT NULL DEFAULT 'api',
    DROP CONSTRAINT IF EXISTS plans_type_key;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_product_type_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_product_type_key UNIQUE (product, type);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_plans_product ON plans(product);

INSERT INTO plans (id, product, name, type, min_seats, max_seats, included_seats, features, is_active, sort_order)
VALUES
    ('plan_db_free', 'db', 'Free', 'free', 1, 1, 1, '["MySQL, MariaDB & SQLite connections","Up to 3 open tabs","E2E Encrypted config sync"]'::jsonb, TRUE, 1),
    ('plan_db_pro', 'db', 'Pro', 'pro', 1, 1, 1, '["All 11 database engines (Postgres, MongoDB, Redis, ClickHouse, MSSQL, Oracle, Qdrant, ES)","Unlimited open tabs","E2E Encrypted config & password sync"]'::jsonb, TRUE, 2)
ON CONFLICT (id) DO UPDATE SET
    product = EXCLUDED.product,
    name = EXCLUDED.name,
    type = EXCLUDED.type,
    features = EXCLUDED.features,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO plan_pricings (id, plan_id, billing_period, duration_days, original_price_per_seat, discounted_price_per_seat, discount_percentage, currency, is_active, sort_order)
VALUES
    ('plan_db_free_monthly', 'plan_db_free', 'monthly', 30, 0, 0, 0, 'IDR', TRUE, 1),
    ('plan_db_pro_monthly', 'plan_db_pro', 'monthly', 30, 30000, 30000, 0, 'IDR', TRUE, 2),
    ('plan_db_pro_yearly', 'plan_db_pro', 'yearly', 365, 360000, 300000, 16.67, 'IDR', TRUE, 3)
ON CONFLICT (plan_id, billing_period) DO UPDATE SET
    duration_days = EXCLUDED.duration_days,
    original_price_per_seat = EXCLUDED.original_price_per_seat,
    discounted_price_per_seat = EXCLUDED.discounted_price_per_seat,
    discount_percentage = EXCLUDED.discount_percentage,
    currency = EXCLUDED.currency,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;
