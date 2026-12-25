CREATE TABLE IF NOT EXISTS public.invoices (
    id UUID PRIMARY KEY,
    user_id UUID REFERENCES public.users(id) ON DELETE CASCADE,
    workspace_id UUID REFERENCES api.workspaces(id) ON DELETE CASCADE,
    plan_id VARCHAR(50),
    plan_pricing_id VARCHAR(50),
    billing_period VARCHAR(20) NOT NULL DEFAULT '',
    product VARCHAR(64) NOT NULL DEFAULT 'api',
    products JSONB NOT NULL DEFAULT '["api"]'::jsonb,
    type VARCHAR(20) NOT NULL DEFAULT 'subscription',
    seats INT NOT NULL,
    price NUMERIC(15, 2) NOT NULL,
    total_amount NUMERIC(15, 2) NOT NULL,
    period_start TIMESTAMPTZ,
    period_end TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    payment_method VARCHAR(50) NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    voucher_id UUID,
    voucher_code VARCHAR(50) NOT NULL DEFAULT '',
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_invoices_user_id ON public.invoices(user_id);
CREATE INDEX IF NOT EXISTS idx_invoices_workspace_id ON public.invoices(workspace_id);
CREATE INDEX IF NOT EXISTS idx_invoices_status ON public.invoices(status);
CREATE INDEX IF NOT EXISTS idx_invoices_type ON public.invoices(type);
CREATE INDEX IF NOT EXISTS idx_invoices_product ON public.invoices(product);
CREATE INDEX IF NOT EXISTS idx_invoices_products ON public.invoices USING GIN (products);
CREATE INDEX IF NOT EXISTS idx_invoices_plan_pricing_id ON public.invoices(plan_pricing_id);

CREATE TABLE IF NOT EXISTS public.vouchers (
    id UUID PRIMARY KEY,
    code VARCHAR(50) NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    discount_type VARCHAR(20) NOT NULL CHECK (discount_type IN ('percentage', 'fixed', 'free_trial')),
    discount_value NUMERIC(15, 2) NOT NULL DEFAULT 0 CHECK (discount_value >= 0),
    trial_days INTEGER NOT NULL DEFAULT 0 CHECK (trial_days >= 0),
    max_used_per_user INTEGER NOT NULL DEFAULT 0 CHECK (max_used_per_user >= 0),
    quota INTEGER NOT NULL DEFAULT 0 CHECK (quota >= 0),
    used_count INTEGER NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    start_date TIMESTAMPTZ NOT NULL,
    end_date TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_vouchers_code ON public.vouchers (UPPER(code));
CREATE INDEX IF NOT EXISTS idx_vouchers_active_dates ON public.vouchers (is_active, start_date, end_date);

CREATE TABLE IF NOT EXISTS public.voucher_plans (
    voucher_id UUID NOT NULL REFERENCES public.vouchers(id) ON DELETE CASCADE,
    plan_id VARCHAR(50) NOT NULL REFERENCES public.plans(id) ON DELETE CASCADE,
    PRIMARY KEY (voucher_id, plan_id)
);

CREATE TABLE IF NOT EXISTS public.voucher_products (
    voucher_id UUID NOT NULL REFERENCES public.vouchers(id) ON DELETE CASCADE,
    product_code VARCHAR(32) NOT NULL REFERENCES public.products(code) ON UPDATE CASCADE ON DELETE CASCADE,
    PRIMARY KEY (voucher_id, product_code)
);

CREATE TABLE IF NOT EXISTS public.voucher_pricings (
    voucher_id UUID NOT NULL REFERENCES public.vouchers(id) ON DELETE CASCADE,
    plan_pricing_id VARCHAR(50) NOT NULL REFERENCES public.plan_pricings(id) ON DELETE CASCADE,
    PRIMARY KEY (voucher_id, plan_pricing_id)
);

CREATE TABLE IF NOT EXISTS public.voucher_users (
    voucher_id UUID NOT NULL REFERENCES public.vouchers(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    PRIMARY KEY (voucher_id, user_id)
);

CREATE TABLE IF NOT EXISTS public.voucher_redemptions (
    id UUID PRIMARY KEY,
    voucher_id UUID NOT NULL REFERENCES public.vouchers(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (invoice_id)
);

CREATE INDEX IF NOT EXISTS idx_voucher_redemptions_voucher_user ON public.voucher_redemptions (voucher_id, user_id);

CREATE TABLE IF NOT EXISTS public.payment_groups (
    id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_payment_groups_sort ON public.payment_groups(sort_order, name);

CREATE TABLE IF NOT EXISTS public.payment_method_configs (
    code VARCHAR(50) PRIMARY KEY,
    provider VARCHAR(50) NOT NULL DEFAULT 'duitku',
    name VARCHAR(100) NOT NULL DEFAULT '',
    group_id UUID REFERENCES public.payment_groups(id) ON DELETE SET NULL,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    min_amount BIGINT NOT NULL DEFAULT 0,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_payment_method_configs_enabled_sort ON public.payment_method_configs(is_enabled, sort_order, code);
CREATE INDEX IF NOT EXISTS idx_payment_method_configs_group_sort ON public.payment_method_configs(group_id, sort_order, code);
CREATE INDEX IF NOT EXISTS idx_payment_method_configs_provider_code ON public.payment_method_configs(provider, code);
