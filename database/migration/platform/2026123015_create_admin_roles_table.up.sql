CREATE TABLE IF NOT EXISTS public.admin_roles (
    id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    slug VARCHAR(64) NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    permissions JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_admin_roles_slug ON public.admin_roles(slug);

ALTER TABLE public.admins
    ADD COLUMN IF NOT EXISTS role_id UUID REFERENCES public.admin_roles(id) ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS idx_admins_role_id ON public.admins(role_id);

-- Seed default system roles (idempotent)
INSERT INTO public.admin_roles (id, name, slug, description, permissions, is_system)
VALUES
    (
        '00000000-0000-4000-8000-000000000001',
        'Super Admin',
        'superadmin',
        'Full unrestricted access to all admin modules and security settings.',
        '["*"]'::jsonb,
        TRUE
    ),
    (
        '00000000-0000-4000-8000-000000000002',
        'Admin',
        'admin',
        'Standard administrator access to operational modules (excludes Administrator & Role management).',
        '["dashboard","users","products","plans","vouchers","payments","invoices","feedbacks","releases","blog","utils"]'::jsonb,
        TRUE
    )
ON CONFLICT (slug) DO NOTHING;

-- Backfill existing admins with matching role_id
UPDATE public.admins a
SET role_id = r.id
FROM public.admin_roles r
WHERE a.role_id IS NULL
  AND LOWER(a.role) = r.slug;

-- Fallback any remaining admins with unknown role strings to the standard 'admin' role
UPDATE public.admins
SET role_id = '00000000-0000-4000-8000-000000000002'
WHERE role_id IS NULL;
