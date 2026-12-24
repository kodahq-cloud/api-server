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
