-- Tạo các DB ngoài DB chính public_service (idempotent): chạy tự động khi volume Postgres mới tạo
-- (/docker-entrypoint-initdb.d) và bằng `make db-create` cho volume đã có. CREATE DATABASE không có IF NOT EXISTS nên
-- dùng \gexec: chỉ chạy lệnh tạo khi DB chưa có.
SELECT format('CREATE DATABASE %I OWNER public_service', name)
FROM unnest(ARRAY['public_service_test', 'notification_service', 'notification_service_test']) AS name
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = name)
\gexec
