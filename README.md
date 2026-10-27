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
make down              # dừng dịch vụ
make erd               # sinh lại ảnh ERD từ khối Mermaid (cần Node.js)
```

- `make run` tự migrate 12 bảng, seed trạng thái hồ sơ và super admin (`SUPER_ADMIN_EMAIL` / `SUPER_ADMIN_PASSWORD`).
- Dữ liệu demo (cán bộ, công dân, hồ sơ mẫu) chỉ được tạo khi `SEED_DEMO=true`, mật khẩu chung `password123` — chỉ dùng cho dev.

| Dịch vụ | Cổng (127.0.0.1) |
|---|---|
| PostgreSQL | 5434 |
| Redis | 6381 |
| Mailpit SMTP / giao diện web | 1025 / 8025 |

Thiết kế cơ sở dữ liệu: [docs/database-erd.md](docs/database-erd.md).
