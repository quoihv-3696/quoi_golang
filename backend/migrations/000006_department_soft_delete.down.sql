-- Dừng (dirty) nếu đã có hai phòng cùng mã / cùng trưởng phòng (một trong đó đã xóa): xử lý tay, không âm thầm xóa dữ liệu.
DROP INDEX idx_departments_leader_id_active;
CREATE UNIQUE INDEX idx_departments_leader_id ON departments (leader_id);

DROP INDEX idx_departments_code_active;
CREATE UNIQUE INDEX idx_departments_code ON departments (lower(code));

ALTER TABLE departments DROP COLUMN IF EXISTS deleted_at;
