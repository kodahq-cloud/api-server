-- Split plans into master plans table and plan_pricings detail table,
-- and add plan_pricing_id + billing_period snapshot columns to invoices.

CREATE TABLE IF NOT EXISTS plan_pricings (
    id VARCHAR(50) PRIMARY KEY,
    plan_id VARCHAR(50) NOT NULL,
    billing_period VARCHAR(20) NOT NULL DEFAULT 'monthly',
    duration_days INT NOT NULL DEFAULT 30,
    original_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    discounted_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    discount_percentage NUMERIC(5, 2) NOT NULL DEFAULT 0,
    currency VARCHAR(10) NOT NULL DEFAULT 'IDR',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT plan_pricings_plan_billing_period_key UNIQUE (plan_id, billing_period)
);

-- Migrate existing plan rows into plan_pricings, mapping each type to a single canonical master plan_id.
WITH canonical_plans AS (
    SELECT DISTINCT ON (type)
        type,
        id AS master_plan_id
    FROM plans
    ORDER BY type,
        CASE WHEN id = 'plan_' || type THEN 0 ELSE 1 END,
        sort_order ASC,
        created_at ASC
)
INSERT INTO plan_pricings (
    id,
    plan_id,
    billing_period,
    duration_days,
    original_price_per_seat,
    discounted_price_per_seat,
    discount_percentage,
    currency,
    is_active,
    sort_order,
    created_at,
    updated_at
)
SELECT
    CASE
        WHEN p.id = 'plan_free' THEN 'plan_free_monthly'
        WHEN p.id = 'plan_pro' THEN 'plan_pro_monthly'
        WHEN p.id = 'plan_pro_yearly' THEN 'plan_pro_yearly'
        WHEN p.id = 'plan_enterprise' THEN 'plan_enterprise_monthly'
        ELSE LEFT(cp.master_plan_id || '_' || p.billing_period, 50)
    END AS id,
    cp.master_plan_id AS plan_id,
    p.billing_period,
    CASE
        WHEN LOWER(p.billing_period) = 'yearly' THEN 365
        WHEN LOWER(p.billing_period) = 'quarterly' THEN 90
        WHEN LOWER(p.billing_period) = 'weekly' THEN 7
        ELSE 30
    END AS duration_days,
    p.original_price_per_seat,
    p.discounted_price_per_seat,
    p.discount_percentage,
    p.currency,
    p.is_active,
    p.sort_order,
    p.created_at,
    p.updated_at
FROM plans p
JOIN canonical_plans cp ON cp.type = p.type
ON CONFLICT (plan_id, billing_period) DO UPDATE SET
    duration_days = EXCLUDED.duration_days,
    original_price_per_seat = EXCLUDED.original_price_per_seat,
    discounted_price_per_seat = EXCLUDED.discounted_price_per_seat,
    discount_percentage = EXCLUDED.discount_percentage,
    currency = EXCLUDED.currency,
    is_active = EXCLUDED.is_active,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;

-- Point voucher_plans to canonical master plan_id before removing duplicate plan rows.
WITH canonical_plans AS (
    SELECT DISTINCT ON (type)
        type,
        id AS master_plan_id
    FROM plans
    ORDER BY type,
        CASE WHEN id = 'plan_' || type THEN 0 ELSE 1 END,
        sort_order ASC,
        created_at ASC
),
remapped_voucher_plans AS (
    SELECT DISTINCT
        vp.voucher_id,
        cp.master_plan_id AS plan_id
    FROM voucher_plans vp
    JOIN plans p ON p.id = vp.plan_id
    JOIN canonical_plans cp ON cp.type = p.type
)
INSERT INTO voucher_plans (voucher_id, plan_id)
SELECT voucher_id, plan_id FROM remapped_voucher_plans
ON CONFLICT DO NOTHING;

DELETE FROM voucher_plans vp
USING plans p
WHERE vp.plan_id = p.id
  AND p.id NOT IN (
      SELECT DISTINCT ON (type) id
      FROM plans
      ORDER BY type,
          CASE WHEN id = 'plan_' || type THEN 0 ELSE 1 END,
          sort_order ASC,
          created_at ASC
  );

-- Add plan_pricing_id and billing_period snapshot columns to invoices.
ALTER TABLE invoices
    ADD COLUMN IF NOT EXISTS plan_pricing_id VARCHAR(50),
    ADD COLUMN IF NOT EXISTS billing_period VARCHAR(20) NOT NULL DEFAULT '';

-- Backfill invoices from existing plan_id values.
UPDATE invoices i
SET
    plan_pricing_id = COALESCE(
        NULLIF(i.plan_pricing_id, ''),
        CASE
            WHEN i.plan_id = 'plan_pro_yearly' THEN 'plan_pro_yearly'
            WHEN i.plan_id = 'plan_pro' THEN 'plan_pro_monthly'
            WHEN i.plan_id = 'plan_free' THEN 'plan_free_monthly'
            WHEN i.plan_id = 'plan_enterprise' THEN 'plan_enterprise_monthly'
            ELSE NULL
        END
    ),
    billing_period = CASE
        WHEN i.billing_period <> '' THEN i.billing_period
        WHEN i.plan_id = 'plan_pro_yearly' THEN 'yearly'
        WHEN i.plan_id IN ('plan_pro', 'plan_free', 'plan_enterprise') THEN 'monthly'
        ELSE ''
    END,
    plan_id = CASE
        WHEN i.plan_id = 'plan_pro_yearly' THEN 'plan_pro'
        ELSE i.plan_id
    END;

-- Remove duplicate plan rows (e.g., plan_pro_yearly) from master plans table.
DELETE FROM plans
WHERE id NOT IN (
    SELECT DISTINCT ON (type) id
    FROM plans
    ORDER BY type,
        CASE WHEN id = 'plan_' || type THEN 0 ELSE 1 END,
        sort_order ASC,
        created_at ASC
);

-- Clean up Pro display name so it's no longer tied to monthly.
UPDATE plans
SET name = 'Pro',
    updated_at = CURRENT_TIMESTAMP
WHERE id = 'plan_pro' AND name = 'Pro (Bulanan)';

-- Drop pricing/billing columns from master plans table.
ALTER TABLE plans
    DROP CONSTRAINT IF EXISTS plans_type_billing_period_key,
    DROP COLUMN IF EXISTS original_price_per_seat,
    DROP COLUMN IF EXISTS discounted_price_per_seat,
    DROP COLUMN IF EXISTS discount_percentage,
    DROP COLUMN IF EXISTS currency,
    DROP COLUMN IF EXISTS billing_period;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_type_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_type_key UNIQUE (type);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plan_pricings_plan_id_fkey'
    ) THEN
        ALTER TABLE plan_pricings
            ADD CONSTRAINT plan_pricings_plan_id_fkey
            FOREIGN KEY (plan_id) REFERENCES plans(id) ON DELETE CASCADE;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_plan_pricings_plan_id ON plan_pricings(plan_id);
CREATE INDEX IF NOT EXISTS idx_invoices_plan_pricing_id ON invoices(plan_pricing_id);
