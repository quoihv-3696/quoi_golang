DROP INDEX IF EXISTS idx_citizens_phone_active;
DROP INDEX IF EXISTS idx_citizens_email_active;
ALTER TABLE citizens ALTER COLUMN phone DROP NOT NULL;
