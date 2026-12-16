ALTER TABLE app_releases
    ADD COLUMN IF NOT EXISTS product VARCHAR(20) NOT NULL DEFAULT 'api';

UPDATE app_releases
SET product = 'api'
WHERE product = '' OR product = 'koda-api';

ALTER TABLE app_releases
    DROP CONSTRAINT IF EXISTS app_releases_version_key;

ALTER TABLE app_releases
    ADD CONSTRAINT app_releases_product_version_key UNIQUE (product, version);

CREATE INDEX IF NOT EXISTS idx_app_releases_product ON app_releases(product);
