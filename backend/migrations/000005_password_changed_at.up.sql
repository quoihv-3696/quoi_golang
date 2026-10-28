-- Đổi mật khẩu thu hồi mọi token phát hành trước đó: middleware so iat của token với cột này (ERD D22).
-- NULL = chưa đổi mật khẩu lần nào kể từ khi có cột, mọi token còn hạn vẫn dùng được.
ALTER TABLE citizens ADD COLUMN password_changed_at timestamptz;
ALTER TABLE staff_accounts ADD COLUMN password_changed_at timestamptz;
