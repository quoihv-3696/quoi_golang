DROP INDEX IF EXISTS idx_applications_assignee_unseen;
ALTER TABLE applications DROP COLUMN assignee_seen_at;
