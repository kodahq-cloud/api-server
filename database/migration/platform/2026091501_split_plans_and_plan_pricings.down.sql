ALTER TABLE plans
    DROP CONSTRAINT IF EXISTS plans_type_key,
    ADD COLUMN IF NOT EXISTS original_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS discounted_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS discount_percentage NUMERIC(5, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS currency VARCHAR(10) NOT NULL DEFAULT 'IDR',
    ADD COLUMN IF NOT EXISTS billing_period VARCHAR(20) NOT NULL DEFAULT 'monthly';

DROP INDEX IF EXISTS idx_invoices_plan_pricing_id;
ALTER TABLE invoices
    DROP COLUMN IF EXISTS plan_pricing_id,
    DROP COLUMN IF EXISTS billing_period;

DROP TABLE IF EXISTS plan_pricings CASCADE;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_type_billing_period_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_type_billing_period_key UNIQUE (type, billing_period);
    END IF;
END $$;
