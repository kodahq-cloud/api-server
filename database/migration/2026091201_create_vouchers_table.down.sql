ALTER TABLE invoices
    DROP COLUMN IF EXISTS discount_amount,
    DROP COLUMN IF EXISTS voucher_code,
    DROP COLUMN IF EXISTS voucher_id;

DROP TABLE IF EXISTS voucher_users;
DROP TABLE IF EXISTS voucher_plans;
DROP TABLE IF EXISTS vouchers;
