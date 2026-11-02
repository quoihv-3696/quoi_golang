-- Hồ sơ giữ bản chụp các trường đang bật của dịch vụ lúc nộp: admin sửa form về sau không làm hồ sơ cũ mất nhãn / kiểu.
-- field_key cho biết tệp đính kèm thuộc trường file nào của form (null với tài liệu cán bộ trả về, hồ sơ cũ).
ALTER TABLE applications ADD COLUMN form_fields jsonb NOT NULL DEFAULT '[]';
ALTER TABLE application_documents ADD COLUMN field_key varchar(50);
