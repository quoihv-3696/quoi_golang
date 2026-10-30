-- Nhóm dịch vụ (phase 08): thứ tự hiển thị, mô tả và xóa mềm. Dịch vụ đã xóa mềm vẫn trỏ tới nhóm (FK RESTRICT) nên
-- nhóm không xóa hẳn; mã chỉ phải không trùng trong các nhóm chưa xóa.
ALTER TABLE service_categories
    ADD COLUMN sort_order  integer NOT NULL DEFAULT 0,
    ADD COLUMN description text,
    ADD COLUMN deleted_at  timestamptz,
    ADD CONSTRAINT chk_service_categories_sort_order CHECK (sort_order >= 0);

DROP INDEX idx_service_categories_code;
CREATE UNIQUE INDEX idx_service_categories_code_active ON service_categories (lower(code)) WHERE deleted_at IS NULL;
