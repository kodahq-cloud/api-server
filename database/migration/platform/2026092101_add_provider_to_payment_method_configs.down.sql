DROP INDEX IF EXISTS idx_payment_method_configs_provider_code;

ALTER TABLE payment_method_configs
    DROP COLUMN IF EXISTS provider;
