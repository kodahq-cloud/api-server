CREATE TABLE IF NOT EXISTS public.products (
    id UUID PRIMARY KEY,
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

CREATE INDEX IF NOT EXISTS idx_products_status_hidden ON public.products(status, is_hidden, sort_order);

CREATE TABLE IF NOT EXISTS public.user_sessions (
    id VARCHAR(255) PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES public.products(id) ON UPDATE CASCADE ON DELETE CASCADE,
    token_id VARCHAR(255) NOT NULL,
    device_name VARCHAR(255) NOT NULL DEFAULT '',
    ip_address VARCHAR(100) NOT NULL DEFAULT '',
    user_agent VARCHAR(500) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_active_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_user_sessions_user_id ON public.user_sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_user_sessions_token_id ON public.user_sessions(token_id);
CREATE INDEX IF NOT EXISTS idx_user_sessions_active ON public.user_sessions(user_id, product_id, expires_at, last_active_at DESC);
CREATE INDEX IF NOT EXISTS idx_user_sessions_user_product_last_active ON public.user_sessions(user_id, product_id, last_active_at DESC);

CREATE TABLE IF NOT EXISTS public.plans (
    id VARCHAR(50) PRIMARY KEY,
    product_id UUID REFERENCES public.products(id) ON UPDATE CASCADE ON DELETE SET NULL,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(50) NOT NULL,
    min_seats INT NOT NULL DEFAULT 1,
    max_seats INT NOT NULL DEFAULT 100,
    included_seats INT NOT NULL DEFAULT 1,
    features JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS plans_product_id_type_key
    ON public.plans (COALESCE(product_id::text, ''), type);
CREATE INDEX IF NOT EXISTS idx_plans_product_id ON public.plans(product_id);

CREATE TABLE IF NOT EXISTS public.plan_pricings (
    id VARCHAR(50) PRIMARY KEY,
    plan_id VARCHAR(50) NOT NULL REFERENCES public.plans(id) ON DELETE CASCADE,
    billing_period VARCHAR(20) NOT NULL DEFAULT 'monthly',
    duration_days INT NOT NULL DEFAULT 30,
    original_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    discounted_price_per_seat NUMERIC(15, 2) NOT NULL DEFAULT 0,
    discount_percentage NUMERIC(5, 2) NOT NULL DEFAULT 0,
    currency VARCHAR(10) NOT NULL DEFAULT 'IDR',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT plan_pricings_plan_billing_period_key UNIQUE (plan_id, billing_period)
);

CREATE INDEX IF NOT EXISTS idx_plan_pricings_plan_id ON public.plan_pricings(plan_id);
