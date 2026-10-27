DROP INDEX idx_service_types_code_active;
CREATE UNIQUE INDEX idx_service_types_code_active ON service_types (code) WHERE deleted_at IS NULL;

DROP INDEX idx_service_categories_code;
CREATE UNIQUE INDEX idx_service_categories_code ON service_categories (code);

DROP INDEX idx_departments_code;
CREATE UNIQUE INDEX idx_departments_code ON departments (code);

DROP INDEX idx_staff_accounts_email_active;
CREATE UNIQUE INDEX idx_staff_accounts_email_active ON staff_accounts (email) WHERE deleted_at IS NULL;
