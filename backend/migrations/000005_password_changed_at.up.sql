-- Đổi mật khẩu thu hồi mọi token phát hành trước đó: token ghi giá trị cột này lúc ký (claim pwv, micro giây),
-- middleware so bằng nhau với giá trị hiện tại, khác thì từ chối (ERD D22).
-- NULL = chưa đổi mật khẩu lần nào kể từ khi có cột (pwv = 0), mọi token còn hạn vẫn dùng được.
ALTER TABLE citizens ADD COLUMN password_changed_at timestamptz;
ALTER TABLE staff_accounts ADD COLUMN password_changed_at timestamptz;
