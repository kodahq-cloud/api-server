DROP INDEX IF EXISTS idx_app_releases_product;

ALTER TABLE app_releases
    DROP CONSTRAINT IF EXISTS app_releases_product_version_key;

ALTER TABLE app_releases
    ADD CONSTRAINT app_releases_version_key UNIQUE (version);

ALTER TABLE app_releases
    DROP COLUMN IF EXISTS product;
