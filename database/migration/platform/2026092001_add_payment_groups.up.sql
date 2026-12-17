CREATE TABLE IF NOT EXISTS payment_groups (
    id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_payment_groups_sort
    ON payment_groups(sort_order, name);

ALTER TABLE payment_method_configs
    ADD COLUMN IF NOT EXISTS group_id UUID REFERENCES payment_groups(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_payment_method_configs_group_sort
    ON payment_method_configs(group_id, sort_order, code);
