DELETE FROM plans WHERE id = 'plan_pro_yearly';

UPDATE plans
SET
    name = 'Pro',
    original_price_per_seat = 50000.0,
    discounted_price_per_seat = 25000.0,
    discount_percentage = 50.0,
    billing_period = 'monthly',
    sort_order = 2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = 'plan_pro';

UPDATE plans
SET sort_order = 3, updated_at = CURRENT_TIMESTAMP
WHERE id = 'plan_enterprise';

ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_type_billing_period_key;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_type_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_type_key UNIQUE (type);
    END IF;
END $$;
