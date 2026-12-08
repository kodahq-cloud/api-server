ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_type_key;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_type_billing_period_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_type_billing_period_key UNIQUE (type, billing_period);
    END IF;
END $$;

UPDATE plans
SET
    name = 'Pro (Bulanan)',
    original_price_per_seat = 60000.0,
    discounted_price_per_seat = 30000.0,
    discount_percentage = 50.0,
    billing_period = 'monthly',
    sort_order = 2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = 'plan_pro';

INSERT INTO plans (id, name, type, original_price_per_seat, discounted_price_per_seat, discount_percentage, min_seats, max_seats, included_seats, currency, billing_period, features, is_active, sort_order)
VALUES (
    'plan_pro_yearly',
    'Pro (Tahunan)',
    'pro',
    720000.0,
    300000.0,
    58.33,
    1,
    100,
    1,
    'IDR',
    'yearly',
    '["Unlimited Team Members & Seats", "High-speed Cloud Sync", "Granular Role-based Access Controls", "Client-side RSA-4096 & AES-256 Encryption", "Priority Email & Community Support", "Hemat 2 Bulan (Bayar 10 Bulan)"]'::jsonb,
    TRUE,
    3
)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    original_price_per_seat = EXCLUDED.original_price_per_seat,
    discounted_price_per_seat = EXCLUDED.discounted_price_per_seat,
    discount_percentage = EXCLUDED.discount_percentage,
    min_seats = EXCLUDED.min_seats,
    max_seats = EXCLUDED.max_seats,
    included_seats = EXCLUDED.included_seats,
    currency = EXCLUDED.currency,
    billing_period = EXCLUDED.billing_period,
    features = EXCLUDED.features,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

UPDATE plans
SET sort_order = 4, updated_at = CURRENT_TIMESTAMP
WHERE id = 'plan_enterprise';
