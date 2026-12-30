DROP INDEX IF EXISTS idx_admins_role_id;
ALTER TABLE public.admins DROP COLUMN IF EXISTS role_id;
DROP TABLE IF EXISTS public.admin_roles;
