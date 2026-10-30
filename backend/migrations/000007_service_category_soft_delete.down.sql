-- Dừng (dirty) nếu đã có hai nhóm cùng mã (một trong đó đã xóa): xử lý tay, không âm thầm xóa dữ liệu.
DROP INDEX idx_service_categories_code_active;
CREATE UNIQUE INDEX idx_service_categories_code ON service_categories (lower(code));

ALTER TABLE service_categories
    DROP CONSTRAINT IF EXISTS chk_service_categories_sort_order,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS sort_order;
