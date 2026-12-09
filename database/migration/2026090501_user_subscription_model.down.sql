DROP INDEX IF EXISTS idx_invoices_user_id;
ALTER TABLE invoices
    DROP COLUMN IF EXISTS plan_id,
    DROP COLUMN IF EXISTS user_id;

ALTER TABLE workspaces
    DROP COLUMN IF EXISTS is_default;

DROP INDEX IF EXISTS idx_users_plan;
ALTER TABLE users
    DROP COLUMN IF EXISTS subscription_end_at,
    DROP COLUMN IF EXISTS current_period_start,
    DROP COLUMN IF EXISTS plan;
