DROP INDEX IF EXISTS idx_invoices_products;
ALTER TABLE invoices DROP COLUMN IF EXISTS products;

DROP INDEX IF EXISTS idx_plans_products;
ALTER TABLE plans
    DROP CONSTRAINT IF EXISTS plans_products_type_key,
    DROP COLUMN IF EXISTS products;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'plans_product_type_key'
    ) THEN
        ALTER TABLE plans ADD CONSTRAINT plans_product_type_key UNIQUE (product, type);
    END IF;
END $$;
