ALTER TABLE payment_method_configs
    ADD COLUMN IF NOT EXISTS provider VARCHAR(50) NOT NULL DEFAULT 'duitku';

CREATE INDEX IF NOT EXISTS idx_payment_method_configs_provider_code
    ON payment_method_configs(provider, code);
