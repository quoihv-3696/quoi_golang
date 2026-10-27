-- Gỡ toàn bộ schema ban đầu, theo thứ tự ngược với phụ thuộc khóa ngoại.
DROP TABLE IF EXISTS activity_logs;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS application_histories;
DROP TABLE IF EXISTS application_documents;
DROP TABLE IF EXISTS applications;
DROP SEQUENCE IF EXISTS application_code_seq;
DROP TABLE IF EXISTS service_assignments;
DROP TABLE IF EXISTS service_types;
DROP TABLE IF EXISTS citizens;
ALTER TABLE IF EXISTS departments DROP CONSTRAINT IF EXISTS fk_departments_leader_id;
DROP TABLE IF EXISTS staff_accounts;
DROP TABLE IF EXISTS departments;
DROP TABLE IF EXISTS service_categories;
DROP TABLE IF EXISTS application_statuses;
