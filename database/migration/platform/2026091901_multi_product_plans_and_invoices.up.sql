-- Support multi-product plans and invoices (e.g. ["api"], ["db"], ["api", "db"]).

ALTER TABLE plans
    ADD COLUMN IF NOT EXISTS products JSONB NOT NULL DEFAULT '["api"]'::jsonb,
    DROP CONSTRAINT IF EXISTS plans_product_type_key;

UPDATE plans
SET products = jsonb_build_array(
    CASE
        WHEN LOWER(COALESCE(product, '')) IN ('db', 'koda-db', 'koda_db') THEN 'db'
        ELSE 'api'
    END
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_products_type_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_products_type_key UNIQUE (products, type);
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_plans_products ON plans USING GIN (products);

ALTER TABLE invoices
    ADD COLUMN IF NOT EXISTS products JSONB NOT NULL DEFAULT '["api"]'::jsonb;

UPDATE invoices
SET products = jsonb_build_array(
    CASE
        WHEN LOWER(COALESCE(product, '')) IN ('db', 'koda-db', 'koda_db') THEN 'db'
        ELSE 'api'
    END
);

CREATE INDEX IF NOT EXISTS idx_invoices_products ON invoices USING GIN (products);
