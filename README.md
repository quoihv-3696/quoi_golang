# quoi_golang

Hệ thống quản lý dịch vụ công (Public Service Management System). Backend Go + PostgreSQL, giao diện quản trị và site công dân Next.js.

## Cấu trúc thư mục

| Thư mục | Nội dung |
|---|---|
| `backend/` | API Go (Echo, GORM): `cmd/api`, `internal/`, migration SQL trong `backend/migrations/`, Swagger sinh ra trong `backend/docs/` |
| `frontend/` | Giao diện quản trị + site công dân Next.js (shadcn/ui), gọi API qua `/api` của chính Next |
| `docs/` | Tài liệu thiết kế: ERD, wireframe |
| `docker/` | Script khởi tạo cho docker-compose |

## Chạy local

Yêu cầu: Go 1.27, Docker. Mọi lệnh `make` chạy từ thư mục gốc repo.

```bash
cp backend/.env.example backend/.env   # chỉnh SUPER_ADMIN_PASSWORD nếu cần
make up                # postgres, redis, mailpit (chờ healthy)
make run               # migrate + seed, rồi chạy HTTP API ở cổng PORT (mặc định 8080)
make test              # go test -race (cần postgres và redis đang chạy)
make lint              # golangci-lint
make swag              # sinh lại Swagger từ annotation trên handler
make migrate-new NAME=add_xxx   # tạo cặp file migration mới trong backend/migrations
make mock              # mock API (Prism) từ backend/docs/swagger.json ở cổng 4010 (cần Node.js)
make down              # dừng dịch vụ
make erd               # sinh lại ảnh ERD từ khối Mermaid (cần Node.js)
```

- `DATABASE_URL`, `REDIS_URL` và `JWT_SECRET` (≥ 32 ký tự) bắt buộc, thiếu (hoặc không kết nối được Redis) thì app dừng ngay; các biến khác xem `backend/.env.example` (test dùng `TEST_DATABASE_URL`, `TEST_REDIS_URL` — mặc định DB 15 của Redis local). API đọc `backend/.env`; cần `STORAGE_DIR` (lưu tệp tải lên, mặc định `./storage` → `backend/storage/`), `SMTP_ADDR` và `MAIL_FROM` (gửi email thông báo, dev dùng Mailpit `localhost:1025`). Tắt server thì API chờ email đang gửi.
- Redis giữ danh sách token đã đăng xuất nên phải chạy `maxmemory-policy noeviction` (như `docker-compose.yml`): chính sách có eviction sẽ xóa các key này khi đầy bộ nhớ và token đã đăng xuất dùng lại được.
- `make run` chạy các migration SQL trong `backend/migrations` (golang-migrate, ghi version vào bảng `schema_migrations`), seed trạng thái hồ sơ và super admin (`SUPER_ADMIN_EMAIL` / `SUPER_ADMIN_PASSWORD`).
- Swagger UI: http://localhost:8080/docs · spec: `/docs/swagger.json` · health: `/api/health`.
- Sau khi sửa annotation phải chạy `make swag` và commit kết quả (`backend/docs/docs.go`, `swagger.json`, `swagger.yaml`), nếu không CI sẽ fail.
- Dữ liệu demo (cán bộ, công dân, hồ sơ mẫu) chỉ được tạo khi `SEED_DEMO=true`, mật khẩu chung `password123` — chỉ dùng cho dev. Seed demo chỉ chạy khi DB chưa có phòng ban nào (kể cả đã xóa mềm), nên muốn có dữ liệu demo mới thì tạo lại DB.
- Danh mục demo theo các nhóm dịch vụ công trên VNeID: 5 nhóm, 21 dịch vụ, 6 cơ quan (giấy tờ cần nộp là các trường file của form). Cán bộ: Công an phường `manager.congan` (trưởng phòng), `staff.congan1`; Phòng Tư pháp - Hộ tịch `manager.tuphap` (trưởng phòng), `staff.tuphap1`, `staff.tuphap2`, `manager.tuphap2` (phải đổi mật khẩu lần đầu); Điện lực quận chưa có trưởng phòng, `staff.dienluc1`, `staff.dienluc2` (cùng phụ trách EVN-CAPMOI); `manager.dienluc@dvc.local` chưa thuộc phòng nào (thử đặt làm trưởng phòng Điện lực). Công an tỉnh, Xuất nhập cảnh, Sở Tư pháp chưa có cán bộ.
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

Ví dụ migration `000004` (SĐT bắt buộc, email/SĐT duy nhất): DB local có công dân thiếu SĐT hoặc trùng email/SĐT thì migration lỗi và dirty. Cách nhanh: `docker compose down -v && make up`; hoặc sửa dữ liệu rồi `make migrate-force V=3` và `make run`.

Migration giữ advisory lock theo session: chạy thẳng vào PostgreSQL, không qua PgBouncer ở chế độ transaction.

## Giao diện quản trị và site công dân (frontend/)

Yêu cầu: Node.js 22, pnpm.

```bash
cd frontend
cp .env.example .env.local   # API_ORIGIN mặc định http://localhost:8080
pnpm install
pnpm dev                     # http://localhost:3000 (công dân) và /admin (quản trị), /api/* được chuyển tới API Go
pnpm format                  # Prettier (CI chạy pnpm format:check)
pnpm format:check && pnpm lint && pnpm typecheck && API_ORIGIN=http://localhost:8080 pnpm build
```

- `API_ORIGIN` bắt buộc khi `pnpm build` (địa chỉ được ghi vào bản build, `pnpm start` dùng lại; đổi thì build lại); thiếu thì build dừng. Chỉ `pnpm dev` mới mặc định `http://localhost:8080`.
- Next chuyển tiếp `/api/*` sang API (`API_ORIGIN`) nên trình duyệt chỉ thấy một origin: cookie đăng nhập httpOnly dùng được, không cần CORS. Dùng mock Prism: `make mock` rồi đặt `API_ORIGIN=http://localhost:4010`.
- Format bằng Prettier (`.prettierrc.json`, rộng 120 cột); bỏ qua code sinh tự động (`api-types.ts`) và component chép từ shadcn CLI (`src/components/ui/`, xem `.prettierignore`) để cập nhật bằng CLI không ra diff thừa.
- Sửa API xong: `make swag` rồi `make gen-api` để sinh lại `frontend/src/lib/api-types.ts`; CI fail nếu file này lệch với Swagger.
- Đăng nhập admin bằng tài khoản cán bộ: super admin seed từ `SUPER_ADMIN_EMAIL` / `SUPER_ADMIN_PASSWORD`, tài khoản demo (`SEED_DEMO=true`) mật khẩu `password123`. Công dân demo (`SEED_DEMO=true`): CCCD `001090012345` / mật khẩu `password123`. Tài khoản bị bắt đổi mật khẩu được đưa tới `/admin/change-password` trước khi dùng chức năng khác.
- Trang quản trị nằm dưới `/admin` (đăng nhập `/admin/login`; đường dẫn gom ở `src/lib/admin-paths.ts`).
- Trang nhật ký hoạt động `/admin/activity-logs` (chỉ super_admin): lọc theo tên người thực hiện, hành động, loại tài khoản, khoảng ngày; nút "Xóa log cũ" chỉ cho chọn ngày cách hôm nay từ 30 ngày trở lên. Dữ liệu demo (`SEED_DEMO=true`) có thêm vài log cũ hơn 30 ngày để thử xóa.
- Trang phòng ban `/admin/departments` (danh sách, tìm kiếm, tạo) và `/admin/departments/:id` (sửa, xóa, đặt / bỏ trưởng phòng, thêm cán bộ — có cảnh báo khi chuyển từ phòng khác —, gỡ cán bộ): super_admin được ghi, manager chỉ xem phòng mình. Sửa đồng thời bị 409 thì hiện toast rồi tải lại.
- Trang dịch vụ (super_admin): `/admin/service-types` là bảng nhóm dịch vụ (thêm / sửa / xóa nhóm); bấm một nhóm → `/admin/service-types/categories/:id` (thông tin nhóm, bảng dịch vụ của nhóm: tìm, lọc trạng thái / phòng ban). Dịch vụ nằm dưới nhóm: `/admin/service-types/categories/:id/services/new` và `/admin/service-types/categories/:id/services/:serviceId` (form dịch vụ, editor trường thu thập dạng bảng, cán bộ phụ trách), breadcrumb "Dịch vụ › nhóm › dịch vụ"; link cũ `/admin/service-types/:serviceId` hoặc sai nhóm tự chuyển về đúng đường dẫn. Manager thấy thẳng danh sách dịch vụ phòng mình, chỉ xem form nhưng được thêm / bỏ cán bộ phụ trách.
- Trang người dùng (super_admin): `/admin/users` mở tab Cán bộ (`/admin/users/staff`), tab Công dân ở `/admin/users/citizens`; mỗi tab có bảng (tìm, lọc trạng thái; cán bộ lọc thêm vai trò / phòng ban), nút tạo mới (`.../new`) và trang chi tiết (`.../:id`) để sửa, khóa / mở khóa, cấp lại mật khẩu, xóa. Tài khoản bị khóa đang đăng nhập sẽ tự bị đăng xuất ở request kế tiếp và thấy lý do ở trang đăng nhập.
- Site công dân (công khai): `/` danh mục dịch vụ (tìm theo tên / mã `?q=`, lọc nhóm `?category_id=`), `/services/:id` chi tiết dịch vụ, `/login` (CCCD + mật khẩu), `/register` (đăng ký xong tự đăng nhập); footer có liên kết "Cán bộ đăng nhập" → `/admin/login`. Nút "Nộp hồ sơ trực tuyến" dẫn tới `/services/:id/apply` (phase 12). Đăng nhập / đăng ký / đăng xuất / `me` gọi API công dân thật (phase 04).
- Trang nộp hồ sơ công dân (phase 12) `/services/:id/apply`: form sinh từ các trường đang bật của dịch vụ, mỗi giấy tờ là một ô chọn tệp (pdf / jpg / png), kiểm phía client giống server (bắt buộc, độ dài, số, ngày, định dạng, loại / cỡ tệp, ≤ 10 tệp), nộp xong hiện mã hồ sơ. Khách → `/login?next=…`; tài khoản phải đổi mật khẩu → `/profile/password`; dịch vụ đổi form giữa lúc điền (409 `stale_update`) thì tải lại form.
- Trang hồ sơ của tôi (phase 14, cần đăng nhập): `/applications` liệt kê hồ sơ mới nộp trước, lọc trạng thái và trang nằm trên URL; `/applications/:code` hiện kết quả (ghi chú kết quả / lý do từ chối), dữ liệu đã khai theo nhãn của bản chụp form, tài liệu theo nhóm có nút tải, dòng thời gian (không hiện tên cán bộ, ẩn tin nhắn chuyển nội bộ) và form nộp bổ sung khi hồ sơ đang `supplement_required`; tự tải lại mỗi 30 giây khi tab đang hiện. Mã hồ sơ ở `/profile` và `/notifications` là liên kết tới chi tiết; header (desktop) có mục "Hồ sơ của tôi". Khách → `/login?next=…`; tài khoản phải đổi mật khẩu → `/profile/password`.
- Trang hồ sơ phía cán bộ (phase 15): `/admin/applications` có tab theo role (Đang xử lý / Đã xử lý cho mọi role, thêm Tất cả cho manager / super admin), bộ lọc trạng thái / dịch vụ / người nộp / khoảng ngày và trang nằm trên URL (bộ lọc người đang giữ mới có ở API, chưa có trên UI), hồ sơ chưa mở xem in đậm kèm nhãn "Mới", tự tải lại mỗi 20 giây; `/admin/applications/:id` hiện người nộp, dữ liệu đã khai, tài liệu, dòng thời gian đầy đủ, thông báo "chỉ xem" khi không còn giữ, nút xóa cho super admin khi hồ sơ đã trả kết quả; mở trang là đánh dấu đã xem. Phase 16: thanh thao tác theo `allowed_actions` (Chuyển tiếp, Yêu cầu bổ sung, Từ chối, Duyệt, Trả kết quả, Tải tài liệu phản hồi) với dialog chuyển hồ sơ (chọn người nhận + tin nhắn), dialog nhập ghi chú / lý do và dialog tải tệp; bộ đếm ký tự đếm chuỗi đã trim theo code point Unicode như server. Mục "Hồ sơ" ở sidebar có badge số hồ sơ mới (tải lại 30 giây, ẩn khi 0, hiện `99+` khi quá 99).
- Trang thông báo công dân (phase 13) `/notifications` (cần đăng nhập): bộ lọc Tất cả / Chưa đọc nằm trên URL, phân trang, bấm một thông báo để đánh dấu đã đọc (dòng đó giữ nguyên chỗ và giữ focus bàn phím tới lần tải sau), nút "Đánh dấu tất cả đã đọc", công tắc nhận email thông báo. Header có chuông kèm số chưa đọc (hiện `9+` khi quá 9), tải lại khi quay lại tab và mỗi 60 giây. Khách → `/login?next=…` (giữ bộ lọc / trang); tài khoản phải đổi mật khẩu → `/profile/password`.
- Trang cá nhân công dân (phase 11, cần đăng nhập): `/profile` xem / sửa họ tên, ngày sinh, giới tính, địa chỉ thường trú, địa chỉ hiện tại, SĐT, email (CCCD chỉ đọc) kèm 5 hồ sơ gần nhất có badge trạng thái; `/profile/password` đổi mật khẩu (`PUT /api/me/password`). Tên ở header dẫn tới `/profile`, banner "phải đổi mật khẩu" dẫn tới `/profile/password`. Tài khoản phải đổi mật khẩu được đưa tới `/profile/password` ngay sau đăng nhập (giữ `?next=`) và khi mở `/profile`; đổi xong về trang `?next=`, mặc định `/profile`. Khách vào các trang này → `/login?next=…`; đang đăng nhập mà bị khóa → `/login?reason=locked`.
- Danh mục trên trang công dân đọc API công khai (phase 09): chỉ dịch vụ đang nhận hồ sơ; tìm theo tên / mã không cần gõ dấu ("dang ky" ra "Đăng ký"); chi tiết lấy "Giấy tờ cần nộp" từ các trường file của form. Lệ phí, thời hạn trong dữ liệu demo không phải số chính thức.
- Phiên công dân nằm trong cookie HttpOnly `citizen_token` (không lưu token ở localStorage); trang hỏi `GET /api/me` để biết đang đăng nhập hay là khách.
- Wireframe các màn quản trị và trang chủ công dân: [docs/wireframes.md](docs/wireframes.md).

## Quy ước API

- Lỗi: `{"error":{"code","message","fields"?}}`
- Danh sách: `{"data":[...],"meta":{"page","size","total"}}`
- Xác thực: token qua header `Authorization: Bearer` (Swagger, công cụ; được ưu tiên) hoặc cookie HttpOnly, SameSite=Strict do API đặt khi đăng nhập: `admin_token` (`POST /api/admin/auth/login`) và `citizen_token` (`POST /api/auth/login`). Đổi mật khẩu thay cookie bằng token mới, đăng xuất xóa cookie. Cờ Secure bật mặc định, máy local chạy http đặt `COOKIE_SECURE=false` (tên cũ `ADMIN_COOKIE_SECURE` vẫn được đọc khi chưa đặt biến mới). Tài khoản phải đổi mật khẩu thì mọi route khác trả 403 `password_change_required`; đăng nhập / đổi mật khẩu sai quá 5 lần trong 15 phút trả 429 `too_many_requests` kèm header `Retry-After` (giây). Đổi mật khẩu thu hồi các token cũ.
- Mã lỗi cần client xử lý riêng: 403 `account_locked` (tài khoản bị super admin khóa; cả hai site tự đăng xuất và báo lý do ở trang đăng nhập); 409 `stale_update` (khóa lạc quan ở mọi `PUT` có `updated_at`: `updated_at` đã cũ, tải lại bản mới rồi mới sửa, không bỏ chỉnh sửa như khi gặp lỗi khác) khác 409 `conflict` (vi phạm luật nghiệp vụ, vd. còn hồ sơ chưa trả kết quả, trùng dữ liệu). Client hủy request giữa chừng → 499 không body, log mức INFO (không phải sự cố server).
- Giới hạn đăng nhập sai đếm theo tên đăng nhập + IP client. Sau Next mọi request đến API từ IP của Next, nên khi deploy đặt `TRUSTED_PROXIES` (IP server Next) và cho proxy ngoài cùng (nginx / LB) ghi IP thật vào `X-Forwarded-For`; không thì ai biết email cán bộ cũng khóa được tài khoản đó 15 phút. Chặn flood theo IP để ở proxy (vd. nginx `limit_req`) — xem "Ngoài DB" trong [docs/database-erd.md](docs/database-erd.md).
- Giới hạn request (áp cho mọi request): body tối đa 1MB và phải gửi xong trong 30s, vượt thì 413 `payload_too_large` / 408 `request_timeout`; route nhận tệp gắn thêm `server.UploadLimits` để nâng lên 10 tệp × `MAX_UPLOAD_MB` + 1MB, tối đa 10 phút. Giới hạn kiểm khi handler đọc body (`Bind`...): route không dùng body thì bỏ qua phần body, không đọc vào bộ nhớ.

- Nhật ký hoạt động (chỉ super_admin):
  - `GET /api/admin/activity-logs`: mới nhất trước; lọc `page`, `size`, `action`, `actor_type`, `actor_id`, `entity_type`, `q`, `from`, `to`. `actor_id` phải kèm `actor_type` (ID công dân và cán bộ đánh số riêng nên có thể trùng; thiếu thì 422). `from` / `to` dạng `YYYY-MM-DD` theo giờ Việt Nam (UTC+7), `to` tính cả ngày đó.
  - `GET /api/admin/activity-logs/actions`: danh mục hành động `{"data":[{"code","label"}]}`.
  - `DELETE /api/admin/activity-logs?before=YYYY-MM-DD`: chỉ nhận ngày cách hôm nay từ 30 ngày trở lên; xóa log trước 00:00 (UTC+7) của ngày đó, trả `{"deleted": N}`. Lần xóa được ghi log ngay trong cùng transaction.
- Phòng ban và cán bộ (`/api/admin/departments`): đọc (`GET /`, `/:id`, `/:id/staff`) cho manager + super_admin, manager chỉ thấy phòng mình (phòng khác / đã xóa → 404); ghi chỉ super_admin: `POST /`, `PUT /:id`, `DELETE /:id`, `GET /:id/staff-candidates` (tối đa 20), `POST /:id/staff` (204), `DELETE /:id/staff/:staffAccountId` (204).
  - `PUT` thay toàn bộ và bắt buộc gửi lại `updated_at` đã đọc (thiếu → 422, khác bản đang lưu → 409 `stale_update`).
  - Xóa phòng là xóa mềm: 409 khi còn hồ sơ chưa trả kết quả của phòng, hoặc khi thành viên còn giữ hồ sơ chưa trả của phòng khác (được chuyển tới, D53); ngược lại gỡ mọi cán bộ, bỏ trưởng phòng, tắt dịch vụ của phòng (mã phòng và trưởng phòng dùng lại được).
  - Mỗi staff / manager thuộc tối đa 1 phòng; thêm người từ phòng khác = chuyển phòng, 409 nếu họ còn giữ hồ sơ chưa trả kết quả hoặc đang là trưởng phòng cũ. Trưởng phòng phải là manager (422), 409 nếu đang lãnh đạo phòng khác. Chi tiết: D24–D26 trong [docs/database-erd.md](docs/database-erd.md).
- Tài khoản công dân và cán bộ (`/api/admin/citizens`, `/api/admin/staff-accounts`, chỉ super_admin): `GET /?page&size&q&status` (cán bộ thêm `role`, `department_id`), `POST /`, `GET /:id`, `PUT /:id`, `PATCH /:id/lock`, `PATCH /:id/unlock`, `PATCH /:id/password`, `DELETE /:id`. Tìm `q` dùng index trigram (extension `pg_trgm`, migration 000009; trusted như `unaccent`).
  - Tạo: super admin nhập mật khẩu ban đầu, tài khoản phải đổi mật khẩu ở lần đăng nhập đầu. `PUT` thay toàn bộ, bắt buộc gửi lại `updated_at` (thiếu → 422, đã cũ → 409 `stale_update`); CCCD của công dân và email của cán bộ không sửa được.
  - Khóa: tài khoản đang đăng nhập bị 403 `account_locked` ở request kế tiếp; mở khóa thu hồi mọi phiên cấp trước đó nên người dùng phải đăng nhập lại. Cấp lại mật khẩu (`PATCH /:id/password`) bắt đổi ở lần đăng nhập sau và thu hồi mọi phiên cũ (D22, D32). Khóa / mở khóa / mật khẩu / đăng nhập không đổi `updated_at`, form sửa đang mở vẫn lưu được (D36). Xóa là xóa mềm: 409 khi còn hồ sơ chưa trả kết quả (công dân: hồ sơ của họ; cán bộ: hồ sơ đang giữ).
  - Cán bộ: staff / manager bắt buộc có phòng ban, super_admin không thuộc phòng nào (422 `department_id`); đổi phòng, đổi trưởng phòng theo luật phase 07 (D25). Xóa cán bộ cùng transaction bỏ trưởng phòng, phân công dịch vụ và `department_id`. Không tự khóa / tự cấp lại mật khẩu / tự xóa / tự đổi vai trò (422; tự đổi mật khẩu qua `PUT /api/admin/me/password`); luôn còn ít nhất một super admin đang hoạt động (khóa, xóa, hạ vai trò người cuối → 409). Chi tiết: D31–D36 trong [docs/database-erd.md](docs/database-erd.md).
- Nhóm dịch vụ (`/api/admin/service-categories`): `GET /` (manager + super_admin, không phân trang, xếp `sort_order` rồi tên, kèm `service_count`); `POST /`, `PUT /:id` (kèm `updated_at`; cũ → 409 `stale_update`), `DELETE /:id` chỉ super_admin. Xóa mềm, 409 khi còn dịch vụ chưa xóa (kể cả đang tắt).
- Dịch vụ (`/api/admin/service-types`): `GET /?page&size&q&category_id&department_id&is_active`, `GET /:id` cho manager (chỉ phòng mình) + super_admin; `POST /`, `PUT /:id` (kèm `updated_at`), `DELETE /:id` chỉ super_admin.
  - `form_fields`: tối đa 20 trường `{key, label, type, required, active, help?, options?, max_length?, min?, max?, multiple?}`, `type` ∈ text, textarea, number, date, select, checkbox, email, phone, file; ràng buộc phải hợp với loại; thuộc tính lạ (vd. gõ nhầm `maxLength`) và ký tự điều khiển trong nhãn / hướng dẫn / lựa chọn bị từ chối. Lỗi trả theo `form_fields[i].<thuộc tính>`.
  - Xóa mềm: 409 khi còn hồ sơ chưa trả kết quả; xóa được thì bỏ mọi cán bộ phụ trách. Đổi phòng ban cũng bỏ mọi cán bộ phụ trách cũ; hồ sơ đã nộp vẫn do phòng cũ xử lý.
  - Cán bộ phụ trách: `GET /:id/assignees`, `POST /:id/assignees` `{staff_account_id}` (204), `DELETE /:id/assignees/:staffAccountId` (204); manager làm được với dịch vụ phòng mình. Người được gán phải là staff / manager đang hoạt động cùng phòng với dịch vụ (422), đã phụ trách → 409.
- Hồ sơ cá nhân công dân (`/api/me/profile`, chỉ token công dân; staff token → 401, `must_change_password` → 403 `password_change_required`, bị khóa → 403 `account_locked`):
  - `GET`: họ tên, ngày sinh, giới tính, CCCD, địa chỉ thường trú, địa chỉ hiện tại, SĐT, email, `updated_at`, `applications_count` và `recent_applications` (tối đa 5, mới nhất trước: `id`, `code`, `service_name`, `status`, `status_name`, `submitted_at`, `returned_at`).
  - `PUT` thay toàn bộ `full_name`, `date_of_birth`, `gender`, `permanent_address`, `address`, `phone`, `email`; bắt buộc gửi lại `updated_at` (thiếu → 422, đã cũ → 409 `stale_update`). `citizen_id_number` gửi khác giá trị đang lưu → 422 (rỗng / `null` / không gửi thì bỏ qua); SĐT / email đã thuộc tài khoản khác → 409 `conflict` kèm `fields`. Trả về cùng dạng với `GET`. Công dân tự sửa được ghi log `citizen.update` (người thực hiện là chính công dân, CCCD trong mô tả bị che). Đổi mật khẩu dùng `PUT /api/me/password` có sẵn.
- Thông báo công dân (`/api/me/notifications`, `/api/me/notification-settings`, chỉ token công dân đã đổi mật khẩu; staff / không token → 401, `must_change_password` → 403 `password_change_required`, bị khóa → 403 `account_locked`):
  - `GET /api/me/notifications?page&size&unread_only`: `{data, meta, unread_count}`, mới nhất trước (`created_at DESC, id DESC`); mỗi dòng `id`, `type`, `title`, `body`, `application_id`, `application_code` (thông báo của hồ sơ đã xóa mềm bị ẩn khỏi danh sách, `unread_count` và đánh dấu đã đọc, D50), `read_at`, `created_at`. `unread_count` là tổng chưa đọc của công dân, không phụ thuộc `unread_only` hay trang. `unread_only` khác `true` / `false` → 422.
  - `PATCH /api/me/notifications/:id/read` → 204, idempotent (đã đọc thì giữ `read_at` đầu tiên); thông báo của người khác / không có → 404. `PATCH /api/me/notifications/read-all` → 204.
  - `GET` / `PUT /api/me/notification-settings` `{email_enabled}` (thiếu → 422, sai kiểu → 400). Đổi cài đặt không đổi `citizens.updated_at` (D36) và được ghi log `citizen.notification_settings`; gửi lại đúng giá trị đang có → 200, không ghi DB / log. Đánh dấu đã đọc cố ý **không** ghi log (trạng thái hiển thị, tránh ngập nhật ký; ngoại lệ của quy tắc "mọi thao tác thay đổi dữ liệu đều ghi log").
  - Tắt email: nộp hồ sơ vẫn tạo thông báo `received` nhưng không gửi email (`emailed_at` NULL). Template 4 loại `received` / `supplement_required` (kèm ghi chú cán bộ) / `approved` (kèm ghi chú kết quả) / `rejected` (kèm lý do) nằm ở `backend/internal/services/notification_templates.go`, phase 16 chỉ việc gọi. Chi tiết: D43 (đã sửa ở D50) trong [docs/database-erd.md](docs/database-erd.md).
- Hồ sơ của tôi (`/api/me/applications`, chỉ token công dân đã đổi mật khẩu; staff / không token → 401, `must_change_password` → 403 `password_change_required`, bị khóa → 403 `account_locked`):
  - `GET /api/me/applications?page&size&status`: mới nộp trước (`submitted_at DESC, id DESC`), mỗi dòng như hồ sơ gần đây ở `/api/me/profile`; `status` sai → 422.
  - `GET /api/me/applications/:code`: chỉ hồ sơ của mình; hồ sơ người khác / không có / mã sai dạng → 404. Trả dịch vụ (có cả khi đã xóa mềm), `form_fields` (bản chụp lúc nộp) + `form_data`, `documents`, `timeline` (cũ nhất trước, không có id / tên cán bộ, tin nhắn chuyển nội bộ bị ẩn), `result_note`, `rejection_reason`, `decided_at`, `returned_at`, `allowed_actions` (`["supplement"]` hoặc `[]`). Client tự hỏi lại định kỳ để theo dõi tiến trình.
  - `GET /api/me/applications/:code/documents/:docId`: tải tệp (`Content-Disposition: attachment` kèm `filename*` UTF-8, `X-Content-Type-Options: nosniff`, mime đã lưu); tài liệu không thuộc hồ sơ của mình → 404.
  - `POST /api/me/applications/:code/supplements`: `multipart/form-data` gồm `note` (tùy chọn, ≤ 2000 ký tự) và `file_1`..`file_10` (≥ 1 tệp, quy tắc tệp như nộp hồ sơ). Chỉ khi hồ sơ `supplement_required`, khác → 409; chủ hồ sơ và trạng thái được kiểm trước khi đọc body. Một transaction: khóa dòng hồ sơ `FOR UPDATE`, thêm tài liệu `supplement` (`field_key` NULL), chuyển `processing` (người giữ không đổi), ghi history `supplement`; lỗi thì xóa tệp đã lưu. Ghi log `application.supplement` (không kèm ghi chú). Trả chi tiết mới nhất.
  - Luật "ai được làm gì ở trạng thái nào" nằm ở package `backend/internal/workflow` (`Can`, `AllowedActions`; sai người → 404 với công dân / 403 với cán bộ, sai trạng thái → 409); phase 15 đã dùng, phase 16 phải dùng lại. Chi tiết: D44–D46 trong [docs/database-erd.md](docs/database-erd.md).
- Quản lý hồ sơ phía cán bộ (`/api/admin/applications`, phase 15; staff / manager / super_admin đã đổi mật khẩu; công dân / không token → 401, `must_change_password` → 403 `password_change_required`, bị khóa → 403 `account_locked`). Phạm vi: super admin mọi hồ sơ; manager hồ sơ của phòng mình, hồ sơ đang ở cán bộ phòng mình, hồ sơ mình đang giữ / từng xử lý; staff hồ sơ mình đang giữ / từng xử lý; hồ sơ đã xóa mềm hoặc ngoài phạm vi → 404 (D47):
  - `GET /api/admin/applications?tab&page&size&status&service_type_id&citizen_q&assignee_id&from&to`: `tab=holding` (mình đang giữ, chưa trả kết quả, kèm `received_at`), `handled` (mình từng thao tác, nay không còn giữ hoặc đã trả kết quả, kèm `my_last_action` + người đang giữ), `all` (toàn bộ phạm vi, chỉ manager / super admin; staff → 422). Mặc định: super admin `all`, còn lại `holding`. `citizen_q` tìm họ tên (không dấu) / email / CCCD người nộp; `from` / `to` là ngày nộp theo giờ Việt Nam (`YYYY-MM-DD`, gồm cả ngày cuối); tham số sai → 422. Mỗi dòng có `is_new` (mình đang giữ mà chưa mở xem).
  - `GET /api/admin/applications/service-options` → `{data: [{id, name, deleted}]}`: mọi dịch vụ cho bộ lọc (kể cả đang tắt, đã xóa; chưa xóa trước rồi theo tên), mọi role cán bộ dùng được (`/api/admin/service-types` chỉ dành cho manager / super admin).
  - `GET /api/admin/applications/unseen-count` → `{count}`: số hồ sơ mình đang giữ, chưa mở xem, chưa trả kết quả (badge "Hồ sơ" ở sidebar).
  - `GET /api/admin/applications/:id`: người nộp (họ tên, CCCD, SĐT, email), người đang giữ, bản chụp form + `form_data`, tài liệu, dòng thời gian đầy đủ (người thao tác, người nhận, ghi chú kể cả tin nhắn chuyển nội bộ), `allowed_actions` từ `workflow.AllowedActions` (hồ sơ chỉ xem thì rỗng), `is_new`.
  - `GET /api/admin/applications/:id/documents/:docId`: tải tệp như phía công dân (`attachment`, `nosniff`), theo phạm vi; tài liệu / tệp không có → 404.
  - `POST /api/admin/applications/:id/seen` → 204: chỉ người đang giữ ghi lần mở đầu tiên (`assignee_seen_at`); người khác / gọi lại vẫn 204 và không đổi gì; không ghi log, không đổi `updated_at` (D49).
  - `DELETE /api/admin/applications/:id`: chỉ super_admin (staff / manager → 403); 409 nếu hồ sơ chưa trả kết quả; xóa mềm, giữ tài liệu / lịch sử / thông báo, ghi log `application.delete`. Thông báo của hồ sơ đã xóa bị ẩn khỏi công dân (D50). Chi tiết: D47–D50 trong [docs/database-erd.md](docs/database-erd.md).
- Xử lý hồ sơ phía cán bộ (`/api/admin/applications/:id/...`, phase 16; cùng điều kiện đăng nhập và phạm vi như phase 15; mỗi thao tác 200 trả lại chi tiết hồ sơ phía cán bộ). Luật ai làm gì ở trạng thái nào nằm ở `backend/internal/workflow`; thứ tự lỗi: JSON hỏng 400 (kiểm trước mọi lỗi khác) → 404 ngoài phạm vi → 403 sai người → 409 sai trạng thái / hồ sơ đã trả kết quả / vừa bị người khác đổi → 422 body (D51):
  - `GET /api/admin/applications/forward-recipients` → `{data: [{id, full_name, role, department: {id, name}}]}`: staff / manager đang hoạt động, đã thuộc phòng ban chưa xóa, trừ người gọi; theo tên phòng, manager trước, rồi họ tên; mọi role cán bộ dùng được.
  - `POST /:id/forward` `{to_staff_account_id, message?}`: người đang giữ, manager của phòng hồ sơ, manager của phòng người đang giữ, super admin; mọi trạng thái, hồ sơ chưa đóng. Người nhận phải là staff / manager đang hoạt động, có phòng ban, khác người gửi và người đang giữ (sai → 422 `to_staff_account_id`). `received` → `processing`, trạng thái khác giữ nguyên; người nhận thấy hồ sơ là "mới" (đặt lại `assignee_seen_at`). `message` (≤ 2000 ký tự) là tin nhắn nội bộ, công dân không thấy.
  - `POST /:id/request-supplement` `{note}` (bắt buộc): người đang giữ; `received` / `processing` → `supplement_required`.
  - `POST /:id/reject` `{reason}` (bắt buộc): người đang giữ hoặc super admin; `received` / `processing` / `supplement_required` → `rejected`.
  - `POST /:id/approve` `{note?}`: manager đang giữ hoặc super admin (staff → 403); `received` / `processing` → `approved`, `note` thành `result_note`.
  - `POST /:id/return-result` `{note?}`: người đang giữ; `approved` / `rejected` → ghi `returned_at`, đóng hồ sơ, không tạo thông báo.
  - `POST /:id/documents` (`multipart/form-data`: `note?` + `file_1`..`file_10`, ≥ 1 tệp, quy tắc tệp như nộp hồ sơ, có `UploadLimits`): người đang giữ, hồ sơ chưa đóng ở mọi trạng thái; thêm tài liệu `response`, công dân thấy và tải được ngay. Kiểm người / trạng thái trước khi đọc body.
  - `note` / `reason` / `message` tối đa 2000 ký tự, tính sau khi trim, theo code point Unicode (quá → 422). Hồ sơ đã trả kết quả chặn mọi thao tác (409).
  - Yêu cầu bổ sung, từ chối, duyệt tạo thông báo + gửi email cho công dân (nếu bật) kèm ghi chú / lý do; trả kết quả và tải tài liệu không tạo thông báo. Activity log `application.forward` / `request_supplement` / `reject` / `approve` / `return_result` / `upload_response` (mô tả có mã hồ sơ, forward thêm tên người nhận, không kèm nội dung ghi chú). Mỗi thao tác một transaction: khóa dòng hồ sơ `FOR UPDATE` và kiểm lại luật (trượt → 409), forward khóa thêm người nhận `FOR SHARE`, dòng hồ sơ chỉ ghi một lần (D52); quá hạn transaction → 503. Chi tiết: D51–D54 trong [docs/database-erd.md](docs/database-erd.md).
- Export / import CSV (phase 17 + 18, chỉ token cán bộ đã đổi mật khẩu; entity `citizens` / `staff` / `departments` / `service-types`):
  - Export tải về `text/csv` (UTF-8 BOM, `Cache-Control: no-store`, tên `<entity>-YYYYMMDD.csv` theo giờ VN): `GET /api/admin/export/applications.csv` (manager / super admin; chỉ hồ sơ trong phạm vi và nhận cùng bộ lọc `tab`, `status`, `service_type_id`, `citizen_q`, `from`, `to` như danh sách hồ sơ), `GET /api/admin/export/{citizens,staff,departments,service-types}.csv` (super admin). Lỗi quyền / bộ lọc trả JSON như thường; mỗi lần export ghi activity log `<entity>.export`.
  - Import (super admin): `GET /api/admin/import/:entity/template` tải file mẫu; `POST /api/admin/import/:entity` (`multipart/form-data`, trường `file`) → 200 `{imported}`. Entity lạ → 404.
  - Giới hạn: ≤ 5 MB, ≤ 5000 dòng dữ liệu, báo tối đa 100 lỗi. Tất cả hoặc không: có lỗi thì không ghi dòng nào. File sai nội dung → 422 `import_invalid` kèm `rows: [{row, column, message}]` (message "File có N lỗi, hiện M lỗi đầu" khi quá 100); trùng với dữ liệu có sẵn hoặc đụng nhau lúc ghi → 409; `DEFAULT_USER_PASSWORD` trống / yếu / còn là giá trị mẫu `change-me…` thì import công dân / cán bộ trả 503. File có ký tự NUL (vd. lưu dạng UTF-16) → 422 `fields.file`. Chi tiết: D55–D59 trong [docs/database-erd.md](docs/database-erd.md).
- Nộp hồ sơ (`POST /api/applications`, chỉ token công dân đã đổi mật khẩu; staff token → 401): `multipart/form-data` gồm `service_type_id`, `form_data` (JSON object theo `key` trường), `service_version` (tùy chọn) và tệp `file_1`..`file_10`; dịch vụ tắt / đã xóa / không có → 404.
  - Trường file trong `form_data` trỏ tới tên ô tệp: `{"ct01_form":"file_1","residence_proof":["file_2","file_3"]}` (mảng khi trường `multiple`).
  - `service_version` = `updated_at` lấy từ `GET /api/services/:id` lúc tải form; khác bản đang lưu → 409 `stale_update` (bỏ trống thì không kiểm).
  - Kiểm theo trường đang bật; giá trị / tệp của trường đã tắt bị bỏ qua. Checkbox bắt buộc phải là `true`; text 255 / textarea 2000 ký tự nếu không có `max_length`; number trong `min..max`; date `YYYY-MM-DD`; select đúng một lựa chọn; email; SĐT được chuẩn hóa; checkbox không gửi lưu `false`; chữ có ký tự điều khiển / ký tự đảo hướng chữ (vd. U+202E) bị từ chối. Lỗi 422 theo `key` trường, `form_data`, `service_type_id`, `service_version`, `file_N` hoặc `files`.
  - `form_data` tối đa 1MB (quá → 413); nhiều key hơn số trường của form (và hơn 20) → một lỗi chung ở `form_data` thay vì lỗi theo từng key lạ.
  - Tệp pdf / jpg / png (sniff nội dung), ≤ `MAX_UPLOAD_MB` / tệp (quá → 413), ≤ 10 tệp; tên tệp được làm sạch.
  - 201 `{id, code, status, status_name, submitted_at}`; mã `HS-YYYYMMDD-NNNNNN` (ngày giờ Việt Nam, số từ sequence). Trong một transaction: tạo hồ sơ + tài liệu + lịch sử `submit` + thông báo `received`, tự giao cho cán bộ phụ trách dịch vụ đang xử lý ít hồ sơ chưa trả nhất (hòa → id nhỏ hơn), không có thì trưởng phòng, không có nữa thì chưa giao. Transaction có hạn 15s (chờ khóa quá lâu → 503, tệp đã lưu bị xóa). Sau commit gửi email xác nhận tới email tài khoản nếu bật `email_notifications` (lỗi chỉ log). Ghi log `application.submit` (không có CCCD / dữ liệu form). Chi tiết: D38–D42 trong [docs/database-erd.md](docs/database-erd.md).
  - Header `Idempotency-Key` (tùy chọn, UUID; sai định dạng → 400): lưu trong DB, duy nhất theo công dân. Gửi lại cùng key → 201 trả hồ sơ đã tạo kèm `Idempotent-Replayed: true`; hồ sơ của key đó đã bị xóa mềm → 409. Kiểm trước khi đọc body (D60).
- Giới hạn upload theo công dân (Redis, áp cho nộp hồ sơ và nộp bổ sung): 1 request chạy cùng lúc, 10 request / 10 phút; vượt → 429 kèm `Retry-After`, Redis lỗi → 503 (không bỏ qua giới hạn). Mọi request upload đều bị đếm, kể cả request bị 422 / 413 và request gửi lại cùng key (D61).
- `GET /api/upload-limits` (công khai): `{max_file_bytes, max_files, allowed_types}`; frontend dùng thay cho giá trị cứng.
- Tải tài liệu (công dân và cán bộ) trả `Cache-Control: private, no-store`.
- Vận hành (D62, D63):
  - Email thông báo đi qua hàng đợi 4 worker, sức chứa 256; đầy thì bỏ email và ghi WARN (thông báo trong ứng dụng vẫn còn). Tắt server xả hàng đợi tối đa 15 giây.
  - Job dọn tệp mồ côi chạy 6 giờ một lần (advisory lock Postgres): chỉ xóa tệp đúng mẫu `yyyy/mm/<32hex>.<pdf|jpg|png>` và `.upload-*` cũ hơn 24 giờ mà không còn được tham chiếu, tối đa 1000 tệp mỗi lượt.
  - Chỉ xóa tệp đã lưu khi chắc chắn rollback trước COMMIT; COMMIT lỗi mà không rõ kết quả thì giữ tệp để job dọn sau.
- Frontend công dân: hết phiên giữa chừng thì hiện hộp thoại đăng nhập lại ngay tại chỗ, giữ nguyên form và tệp đã chọn.
- Danh mục công khai (không cần đăng nhập): `GET /api/service-categories` (chỉ nhóm có dịch vụ đang nhận, `{data:[{id, name, description}]}`), `GET /api/services?page&size&q&category_id` (dịch vụ đang nhận, xếp theo tên), `GET /api/services/:id` (chỉ trường đang bật, kèm `updated_at` để gửi lại làm `service_version` khi nộp hồ sơ; dịch vụ tắt / đã xóa → 404). Tìm `q` (cả ở admin) không phân biệt hoa thường và không cần dấu nhờ extension `unaccent` (migration 000008): user DB khi deploy cần quyền tạo extension (unaccent là trusted extension từ PostgreSQL 13).
- Body JSON sai UTF-8 → 400; ký tự NUL trong ô văn bản → 422 cho ô đó (cả `full_name`, `permanent_address`, `address`, `email` có NUL / UTF-8 sai: đăng ký, admin tạo / sửa công dân, sửa hồ sơ cá nhân dùng chung một validator; trước đây trả 500).
- Ghi log (cho dev): sau khi một thao tác thay đổi dữ liệu thành công, service gọi `ActivityLogService.Log(ctx, services.ActivityEntry{...})`. Ghi theo kiểu best-effort (lỗi ghi log không làm hỏng thao tác chính); người thực hiện và IP client lấy từ context của request. Mã hành động và nhãn tiếng Việt khai báo trong `backend/internal/models/activity_log_actions.go`.

## Dùng CSV với Excel (export / import)

- Lưu file bằng "CSV UTF-8"; file dùng `;` làm dấu phân cách cũng được nhận. Cột lạ bị bỏ qua, cột thiếu là lỗi file.
- Export bọc CCCD / SĐT / mã / ngày sinh dạng `="…"` để Excel giữ số 0 đầu và không đổi ngày sinh sang định dạng ngày của máy (import chỉ nhận `YYYY-MM-DD`); tự gõ file thì định dạng các cột này là Text. Ô `="…"` phải nằm trong cặp nháy CSV như Excel lưu, và chỉ được gỡ khi bên trong là chữ số / dấu `-`.
- Thứ tự import: phòng ban → cán bộ (bắt buộc `department_code`); lĩnh vực phải có sẵn trước khi import dịch vụ.
- Tài khoản import dùng mật khẩu `DEFAULT_USER_PASSWORD` (`backend/.env`; trống, yếu hoặc còn là giá trị mẫu `change-me…` thì import tài khoản bị 503 — đặt mật khẩu riêng vì công dân đăng nhập bằng CCCD) và phải đổi mật khẩu ở lần đăng nhập đầu. Dịch vụ import ở trạng thái tắt.
- File export cán bộ có dòng super_admin và cán bộ chưa có phòng ban: muốn import lại thì bỏ các dòng đó.

Thiết kế cơ sở dữ liệu: [docs/database-erd.md](docs/database-erd.md).
