DELETE FROM plan_pricings WHERE id IN ('plan_db_free_monthly', 'plan_db_pro_monthly', 'plan_db_pro_yearly');
DELETE FROM plans WHERE id IN ('plan_db_free', 'plan_db_pro');
DROP INDEX IF EXISTS idx_plans_product;
ALTER TABLE plans DROP COLUMN IF EXISTS product;
DROP TABLE IF EXISTS user_subscriptions;
