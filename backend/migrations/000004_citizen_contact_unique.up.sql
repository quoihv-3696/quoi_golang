-- Mỗi công dân một CCCD, một email, một số điện thoại (bắt buộc như email): thông báo luôn đến đúng một tài khoản.
-- Unique chỉ tính tài khoản chưa xóa (giống CCCD); email so không phân biệt hoa thường.
-- Dữ liệu cũ đang trùng hoặc thiếu SĐT thì migration dừng ở đây (dirty) để xử lý tay, không âm thầm bỏ qua.
ALTER TABLE citizens ALTER COLUMN phone SET NOT NULL;
CREATE UNIQUE INDEX idx_citizens_email_active ON citizens (lower(email)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_citizens_phone_active ON citizens (phone) WHERE deleted_at IS NULL;
