# quoi_golang

Hệ thống quản lý dịch vụ công (Public Service Management System). Backend Go + PostgreSQL.

## Cấu trúc thư mục

| Thư mục | Nội dung |
|---|---|
| `backend/` | API Go (GORM, PostgreSQL): `cmd/api`, `internal/` |
| `docs/` | Tài liệu thiết kế: ERD |
| `docker/` | Script khởi tạo cho docker-compose |

## Chạy local

Yêu cầu: Go 1.27, Docker. Mọi lệnh `make` chạy từ thư mục gốc repo.

```bash
cp backend/.env.example backend/.env   # chỉnh SUPER_ADMIN_PASSWORD nếu cần
make up                # postgres, redis, mailpit (chờ healthy)
make run               # migrate + seed database (HTTP API thêm ở bước sau)
make test              # go test -race (cần postgres đang chạy)
make migrate-new NAME=add_xxx   # tạo cặp file migration mới trong backend/migrations
make down              # dừng dịch vụ
make erd               # sinh lại ảnh ERD từ khối Mermaid (cần Node.js)
```

- `DATABASE_URL` bắt buộc (thiếu thì app dừng ngay); giá trị cho máy local có sẵn trong `backend/.env.example`.
- `make run` chạy các migration SQL trong `backend/migrations` (golang-migrate, ghi version vào bảng `schema_migrations`), seed trạng thái hồ sơ và super admin (`SUPER_ADMIN_EMAIL` / `SUPER_ADMIN_PASSWORD`).
- Dữ liệu demo (cán bộ, công dân, hồ sơ mẫu) chỉ được tạo khi `SEED_DEMO=true`, mật khẩu chung `password123` — chỉ dùng cho dev.
- Đổi schema: tạo migration mới, không sửa file đã merge. DB local tạo từ bản cũ (AutoMigrate, chưa có `schema_migrations`) thì tạo lại bằng `docker compose down -v && make up`.

| Dịch vụ | Cổng (127.0.0.1) |
|---|---|
| PostgreSQL | 5434 |
| Redis | 6381 |
| Mailpit SMTP / giao diện web | 1025 / 8025 |

### Khi migration bị dirty

Migration lỗi giữa chừng (vd. dữ liệu cũ vi phạm ràng buộc mới) thì `schema_migrations.dirty = true` và app không khởi động cho tới khi xử lý:

1. Đọc lỗi trong log (có tên ràng buộc / index), sửa dữ liệu hoặc sửa file migration chưa merge.
2. Nếu migration đã chạy dở một phần thì tự hoàn tác phần đó (mỗi file chạy trong 1 transaction nên thường không có).
3. Đánh dấu version cuối chạy thành công: `DATABASE_URL=postgres://... make migrate-force V=<version>` rồi `make run`.

Migration giữ advisory lock theo session: chạy thẳng vào PostgreSQL, không qua PgBouncer ở chế độ transaction.

Thiết kế cơ sở dữ liệu: [docs/database-erd.md](docs/database-erd.md).
