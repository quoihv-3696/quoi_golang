-- Khóa chống nộp trùng do client sinh (header Idempotency-Key). NULL = request không gửi khóa.
ALTER TABLE applications ADD COLUMN idempotency_key uuid;
-- Duy nhất theo từng công dân: hai công dân dùng trùng UUID vẫn không đụng nhau. Hồ sơ không có khóa không bị ràng buộc.
CREATE UNIQUE INDEX idx_applications_citizen_idempotency ON applications (citizen_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
