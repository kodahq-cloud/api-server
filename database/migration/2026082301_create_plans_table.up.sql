CREATE TABLE IF NOT EXISTS plans (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(50) NOT NULL UNIQUE,
    original_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    discounted_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    discount_percentage NUMERIC(5, 2) NOT NULL DEFAULT 0,
    min_seats INT NOT NULL DEFAULT 1,
    max_seats INT NOT NULL DEFAULT 100,
    included_seats INT NOT NULL DEFAULT 1,
    currency VARCHAR(10) NOT NULL DEFAULT 'IDR',
    billing_period VARCHAR(20) NOT NULL DEFAULT 'monthly',
    features JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Seed initial plans
INSERT INTO plans (id, name, type, original_price_per_seat, discounted_price_per_seat, discount_percentage, min_seats, max_seats, included_seats, currency, billing_period, features, is_active, sort_order)
VALUES 
(
    'plan_free',
    'Free',
    'free',
    0.0,
    0.0,
    0.0,
    1,
    2,
    2,
    'IDR',
    'monthly',
    '["Up to 2 Team Members", "Local SQLite Storage", "Client-side Zero-Knowledge Encryption", "Community Support"]'::jsonb,
    TRUE,
    1
),
(
    'plan_pro',
    'Pro',
    'pro',
    50000.0,
    25000.0,
    50.0,
    1,
    100,
    1,
    'IDR',
    'monthly',
    '["Unlimited Team Members & Seats", "High-speed Cloud Sync", "Granular Role-based Access Controls", "Client-side RSA-4096 & AES-256 Encryption", "Priority Email & Community Support"]'::jsonb,
    TRUE,
    2
),
(
    'plan_enterprise',
    'Enterprise',
    'enterprise',
    300000.0,
    300000.0,
    0.0,
    10,
    1000,
    10,
    'IDR',
    'monthly',
    '["Everything in Pro", "Custom Seat Allocations", "Dedicated Support Manager", "Custom SLAs & Compliance Reports", "Custom SSO & Identity Integrations"]'::jsonb,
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
    updated_at = CURRENT_TIMESTAMP;
