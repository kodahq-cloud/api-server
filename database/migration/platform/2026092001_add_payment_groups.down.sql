DROP INDEX IF EXISTS idx_payment_method_configs_group_sort;

ALTER TABLE payment_method_configs
    DROP COLUMN IF EXISTS group_id;

DROP INDEX IF EXISTS idx_payment_groups_sort;
DROP TABLE IF EXISTS payment_groups;
