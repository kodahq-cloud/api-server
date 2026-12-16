DELETE FROM plan_pricings WHERE id IN ('plan_db_free_monthly', 'plan_db_pro_monthly', 'plan_db_pro_yearly');
DELETE FROM plans WHERE id IN ('plan_db_free', 'plan_db_pro');
ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_product_type_key;
DROP INDEX IF EXISTS idx_plans_product;
ALTER TABLE plans DROP COLUMN IF EXISTS product;
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_type_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_type_key UNIQUE (type);
    END IF;
END $$;
DROP TABLE IF EXISTS user_subscriptions;
