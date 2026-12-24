-- Seed default superadmin account
INSERT INTO public.admins (id, name, email, password, role, is_active, created_at, updated_at)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'Super Admin',
    'tss@kodahq.cloud',
    '$2b$10$SqwOMpXCQf9xxQt24JPLV.gJ2IhZGMuSI9MlN9Q3jjA3YdFz.dnmu',
    'superadmin',
    TRUE,
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
)
ON CONFLICT (email) DO NOTHING;

-- Seed default Koda products
INSERT INTO public.products (code, slug, name, description, path, status, is_hidden, aliases, sort_order, created_at, updated_at)
VALUES
    ('api',  'koda-api',  'Koda API',  'API client and collaborative testing platform', '/koda-api',  'active', FALSE, '["api","koda-api","koda_api"]'::jsonb,   1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('db',   'koda-db',   'Koda DB',   'Multi-engine database client and query studio', '/koda-db',   'active', FALSE, '["db","koda-db","koda_db"]'::jsonb,      2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('term', 'koda-term', 'Koda Term', 'Terminal & SSH workspace with encrypted sync',  '/koda-term', 'active', TRUE,  '["term","koda-term","koda_term"]'::jsonb, 3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
ON CONFLICT (code) DO UPDATE SET
    slug = EXCLUDED.slug,
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    path = EXCLUDED.path,
    aliases = EXCLUDED.aliases,
    sort_order = EXCLUDED.sort_order,
    updated_at = CURRENT_TIMESTAMP;
