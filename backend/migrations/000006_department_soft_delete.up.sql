-- Phòng ban xóa mềm (phase 07): hồ sơ, dịch vụ, lịch sử vẫn trỏ tới phòng đã xóa (FK RESTRICT) nên không xóa hẳn.
-- Mã và trưởng phòng chỉ phải không trùng trong các phòng chưa xóa: tạo lại được mã của phòng đã xóa.
ALTER TABLE departments ADD COLUMN deleted_at timestamptz;

DROP INDEX idx_departments_code;
CREATE UNIQUE INDEX idx_departments_code_active ON departments (lower(code)) WHERE deleted_at IS NULL;

DROP INDEX idx_departments_leader_id;
CREATE UNIQUE INDEX idx_departments_leader_id_active ON departments (leader_id) WHERE deleted_at IS NULL;
