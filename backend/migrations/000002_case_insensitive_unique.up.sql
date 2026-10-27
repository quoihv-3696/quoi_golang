-- Unique không phân biệt hoa thường: 'Admin@x.vn' và 'admin@x.vn' là cùng một tài khoản, 'TP' và 'tp' là cùng một mã.
-- Dữ liệu cũ đang trùng theo kiểu này thì migration dừng ở đây (dirty) để xử lý tay, không âm thầm bỏ qua.
DROP INDEX idx_staff_accounts_email_active;
CREATE UNIQUE INDEX idx_staff_accounts_email_active ON staff_accounts (lower(email)) WHERE deleted_at IS NULL;

DROP INDEX idx_departments_code;
CREATE UNIQUE INDEX idx_departments_code ON departments (lower(code));

DROP INDEX idx_service_categories_code;
CREATE UNIQUE INDEX idx_service_categories_code ON service_categories (lower(code));

DROP INDEX idx_service_types_code_active;
CREATE UNIQUE INDEX idx_service_types_code_active ON service_types (lower(code)) WHERE deleted_at IS NULL;
