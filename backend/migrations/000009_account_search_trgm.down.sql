DROP INDEX IF EXISTS idx_staff_accounts_search_email;
DROP INDEX IF EXISTS idx_staff_accounts_search_name;
DROP INDEX IF EXISTS idx_citizens_search_phone;
DROP INDEX IF EXISTS idx_citizens_search_email;
DROP INDEX IF EXISTS idx_citizens_search_cccd;
DROP INDEX IF EXISTS idx_citizens_search_name;
DROP FUNCTION IF EXISTS public.f_unaccent(text);
DROP EXTENSION IF EXISTS pg_trgm;
