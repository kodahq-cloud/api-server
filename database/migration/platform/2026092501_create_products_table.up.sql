-- Create products catalog table so products can be added, removed, hidden,
-- toggled by status, and configured with a canonical route path from DB.

CREATE TABLE IF NOT EXISTS products (
    code VARCHAR(32) PRIMARY KEY,
    slug VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    path VARCHAR(255) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    is_hidden BOOLEAN NOT NULL DEFAULT FALSE,
    aliases JSONB NOT NULL DEFAULT '[]'::jsonb,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT products_status_check CHECK (status IN ('active', 'beta', 'coming_soon', 'inactive'))
);

CREATE INDEX IF NOT EXISTS idx_products_status_hidden ON products (status, is_hidden, sort_order);

-- Seed default Koda products
INSERT INTO products (code, slug, name, description, path, status, is_hidden, aliases, sort_order)
VALUES
    ('api',  'koda-api',  'Koda API',  'API client and collaborative testing platform', '/koda-api',  'active', FALSE, '["api","koda-api","koda_api"]'::jsonb,   1),
    ('db',   'koda-db',   'Koda DB',   'Multi-engine database client and query studio', '/koda-db',   'active', FALSE, '["db","koda-db","koda_db"]'::jsonb,      2),
    ('term', 'koda-term', 'Koda Term', 'Terminal & SSH workspace with encrypted sync',  '/koda-term', 'active', TRUE,  '["term","koda-term","koda_term"]'::jsonb, 3)
ON CONFLICT (code) DO UPDATE SET
    slug = EXCLUDED.slug,
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    path = EXCLUDED.path,
    aliases = EXCLUDED.aliases,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;
