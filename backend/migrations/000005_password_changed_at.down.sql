ALTER TABLE staff_accounts DROP COLUMN IF EXISTS password_changed_at;
ALTER TABLE citizens DROP COLUMN IF EXISTS password_changed_at;
