-- Tìm tài khoản ở trang quản trị (phase 10): ô q khớp chuỗi con (ILIKE '%...%') theo họ tên không dấu, CCCD, email,
-- SĐT. B-tree không dùng được cho mẫu bắt đầu bằng %, nên không có index thì mỗi lần tìm quét cả bảng (hai lần: đếm và
-- lấy trang); bảng citizens lớn dần theo số người dân (D35). pg_trgm là extension contrib, trusted từ PG13 như unaccent.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- unaccent() chỉ là STABLE (từ điển tra theo search_path, có thể đổi) nên không dùng trong index được. f_unaccent gắn cố
-- định từ điển public.unaccent nên khai IMMUTABLE an toàn; query phải gọi đúng f_unaccent(cột) thì planner mới dùng index.
-- Giả định như 000008: extension và hàm nằm ở schema public (search_path mặc định).
CREATE FUNCTION public.f_unaccent(text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT public.unaccent('public.unaccent'::regdictionary, $1) $$;

-- Chỉ tài khoản chưa xóa (danh sách quản trị luôn lọc deleted_at IS NULL).
CREATE INDEX idx_citizens_search_name ON citizens USING gin (f_unaccent(full_name) gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_citizens_search_cccd ON citizens USING gin (citizen_id_number gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_citizens_search_email ON citizens USING gin (email gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_citizens_search_phone ON citizens USING gin (phone gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_staff_accounts_search_name ON staff_accounts USING gin (f_unaccent(full_name) gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_staff_accounts_search_email ON staff_accounts USING gin (email gin_trgm_ops) WHERE deleted_at IS NULL;
