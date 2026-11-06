DROP INDEX IF EXISTS idx_applications_citizen_idempotency;
ALTER TABLE applications DROP COLUMN idempotency_key;
