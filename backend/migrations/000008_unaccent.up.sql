-- Tìm dịch vụ không dấu (phase 09): "dang ky" khớp "Đăng ký". unaccent là extension contrib của Postgres (trusted từ
-- PG13: chủ database tạo được, không cần superuser).
CREATE EXTENSION IF NOT EXISTS unaccent;
