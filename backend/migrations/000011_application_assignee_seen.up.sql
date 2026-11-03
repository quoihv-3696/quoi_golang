-- NULL = người đang giữ hồ sơ chưa mở xem (badge "hồ sơ mới" của cán bộ). Nộp hồ sơ, nộp bổ sung và chuyển hồ sơ đặt lại NULL.
ALTER TABLE applications ADD COLUMN assignee_seen_at timestamptz;
-- Hồ sơ đã giao từ trước migration coi như đã xem: không thì sau khi triển khai mọi hồ sơ đang giữ đều hiện "mới".
UPDATE applications SET assignee_seen_at = now() WHERE assignee_id IS NOT NULL;
-- Index riêng cho đếm badge: chỉ hồ sơ chưa xem, chưa trả, chưa xóa nên rất nhỏ.
CREATE INDEX idx_applications_assignee_unseen ON applications (assignee_id)
    WHERE assignee_seen_at IS NULL AND returned_at IS NULL AND deleted_at IS NULL;
