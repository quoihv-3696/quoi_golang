# quoi_golang

Hệ thống quản lý dịch vụ công (Public Service Management System). Công dân đăng ký, xem danh mục dịch vụ, nộp hồ sơ kèm tệp và theo dõi kết quả; cán bộ (staff, manager) xử lý hồ sơ theo luồng chuyển tiếp - duyệt - trả kết quả; super admin quản lý tài khoản, phòng ban, dịch vụ, nhật ký hoạt động và import / export CSV.

Mục lục: [Kiến trúc](#kiến-trúc) · [Chạy local](#chạy-local-dưới-10-phút) · [Biến môi trường](#biến-môi-trường) · [Tài khoản demo](#tài-khoản-demo-theo-role) · [Test](#test) · [Vận hành](#ghi-chú-vận-hành) · [Demo](#demo-và-đối-chiếu-requirement)

## Kiến trúc

| Thư mục | Nội dung |
|---|---|
| `backend/` | API Go (Echo, GORM, PostgreSQL, Redis; đẩy event sang RabbitMQ qua outbox): `cmd/api`, `internal/`, migration SQL trong `backend/migrations/`, Swagger sinh ra trong `backend/docs/` |
| `notification-service/` | Service Go thứ hai (Echo, pgx, RabbitMQ): nhận event từ API để gửi email (retry + DLQ) và đẩy realtime qua WebSocket `GET /ws` (thông báo mới cho công dân, tin chat nội bộ cho cán bộ, giao diện ở `/admin/messages`). DB riêng `notification_service`, migration trong `notification-service/migrations/`, cổng 8081 |
| `events/` | Module Go dùng chung: envelope event, exchange `psms.events`, routing key; package `events/authcontract` là hợp đồng access token (claims, EdDSA, key Redis thu hồi, ký / kiểm) |
| `frontend/` | Site công dân và trang quản trị `/admin` bằng Next.js (shadcn/ui); trình duyệt chỉ gọi `/api/*` của Next, Next chuyển tiếp sang API Go |
| `docs/` | Tài liệu thiết kế và hướng dẫn (bảng dưới) |
| `docker/` | Script khởi tạo cho docker-compose |
| `scripts/` | Script cho CI (kiểm số migration) |

```text
Browser ─REST─▶ Next (rewrite /api/*) ─▶ API Go (Echo, ký access token EdDSA)
   │                                      ├─tx─▶ PostgreSQL public_service (+ outbox_events, chat, refresh_tokens, digest_runs)
   │                                      ├─────▶ Redis: token thu hồi, throttle đăng nhập, rate limit, cache danh mục
   │                                      ├─ email tài khoản mới (mật khẩu tạm) ─SMTP─▶ Mailpit
   │                                      └─ relay outbox ─▶ RabbitMQ psms.events ─▶ psms.email (+ retry 1m/5m/30m, DLQ)
   │                                                                                    │
   │                                                              notification-service ◀┘ ─SMTP─▶ Mailpit
   │                                                              (DB notification_service; publish notification.emailed ─▶ API ghi emailed_at, tự trả kết quả)
   └── WebSocket GET :8081/ws (xác thực bằng tin nhắn đầu, khóa công khai) ◀── push queue riêng mỗi instance ◀── psms.events
```

Ba module Go nằm chung `go.work` ở gốc repo (`backend`, `events`, `notification-service`), nên `go build` / `go test` trong từng thư mục tự dùng code `events` ngay bên cạnh. `backend/go.mod` và `notification-service/go.mod` vẫn khai báo `require` + `replace github.com/awesome-academy/quoi_golang/events => ../events` vì `go mod tidy` bỏ qua `go.work`; CI build từng module với `GOWORK=off` để bắt `require` / `replace` lệch. Module `events` ngoài hợp đồng event (package gốc, không phụ thuộc gì) còn chứa các gói dùng chung: `rabbitmq` (kết nối, topology, topology email, helper test `rabbittest`), `mailer` (SMTP) và `emailtemplate` (chuyển từ `backend/internal` và `notification-service/internal`). Lệnh `make test` / `vet` / `lint` lặp qua cả 3 module (`./...` không vượt ranh giới module).

| Tài liệu | Nội dung |
|---|---|
| [docs/database-erd.md](docs/database-erd.md) | Thiết kế CSDL: ERD, từ điển dữ liệu, các quyết định D… |
| [Luồng xử lý hồ sơ](docs/database-erd.md#4-dữ-liệu-cấu-hình) | Mục 4 của ERD: trạng thái, bảng "ai làm gì ở trạng thái nào" |
| [docs/wireframes.md](docs/wireframes.md) | Wireframe các màn quản trị và trang chủ công dân |
| [docs/api.md](docs/api.md) | Quy ước API (lỗi, xác thực, giới hạn, ghi log), dùng CSV với Excel |
| [docs/frontend.md](docs/frontend.md) | Hành vi từng trang giao diện (site công dân, trang quản trị) |
| [docs/demo-script.md](docs/demo-script.md) | Kịch bản demo 15 phút |
| [docs/requirement-traceability.md](docs/requirement-traceability.md) | Đối chiếu từng mục requirement với endpoint, trang UI, test |

## Chạy local dưới 10 phút

Yêu cầu: Go 1.27, Docker, Node.js 22, pnpm. Mọi lệnh `make` chạy từ thư mục gốc repo.

```bash
cp backend/.env.example backend/.env   # đặt SUPER_ADMIN_PASSWORD (>= 12 ký tự) và DEFAULT_USER_PASSWORD; SEED_DEMO=true để có dữ liệu demo
make up                                # postgres, redis, mailpit, rabbitmq (chờ healthy)
make db-create                         # tạo DB test + DB notification_service (chạy lại được; volume mới thì đã tự tạo)
make keygen                            # in JWT_PRIVATE_KEY= (bắt buộc) và JWT_PUBLIC_KEY=; dán dòng JWT_PRIVATE_KEY= vào backend/.env
make run                               # migrate + seed, rồi chạy API ở cổng PORT (mặc định 8080); để chạy nguyên terminal này
```

Thứ tự chạy: `make up` → `make db-create` → `make keygen` → `make run` (API) → `make run-notification` (terminal 2) → `pnpm dev` (terminal 3). Cấu hình nằm ở ba nơi: `backend/.env`, `notification-service/.env` (cần `JWT_PUBLIC_KEY` của `make keygen`) và `frontend/.env.local` (`API_ORIGIN`, `NEXT_PUBLIC_WS_URL`); bảng biến ở mục [Biến môi trường](#biến-môi-trường).

`DEFAULT_USER_PASSWORD` phải hợp lệ (>= 8 ký tự, không còn là giá trị mẫu `change-me`), nếu không import tài khoản bằng CSV trả 503. Đổi `PORT` thì đặt `API_ORIGIN` trong `frontend/.env.local` trùng cổng đó (vd. `PORT=18080` thì `API_ORIGIN=http://localhost:18080`), nếu không frontend gọi nhầm cổng 8080.

notification-service (bắt buộc để email thông báo được gửi và thông báo / chat realtime tới trình duyệt; chạy ở terminal riêng):

```bash
cp notification-service/.env.example notification-service/.env   # điền JWT_PUBLIC_KEY (dòng JWT_PUBLIC_KEY= của make keygen); REDIS_URL, WS_ALLOWED_ORIGINS xem bảng biến môi trường
make run-notification                  # migrate DB notification_service rồi chạy ở cổng 8081; Ctrl+C dừng êm (< 15s)
curl localhost:8081/health             # {"status":"ok","db":"ok","rabbitmq":"ok","topology":"ok","email_dlq_depth":0,"ws_connections":0}
```

RabbitMQ tắt thì service vẫn chạy và tự nối lại; `/health` trả 200 `"status":"degraded","rabbitmq":"down"` (bỏ trường `email_dlq_depth` vì không đọc được; broker không trả lời trong 2s cũng bỏ trường này). Mất DB thì 503. `ws_connections` là số socket WebSocket đã xác thực của instance này. `email_dlq_depth` là số email đang park trong DLQ (khác 0 thì xem [Email qua notification-service](#email-qua-notification-service)); `topology` là `error` (status `degraded`, vẫn 200) khi một queue email đã tồn tại với args lệch định nghĩa, cần người xử lý.

Mở terminal thứ hai cho frontend:

```bash
cd frontend
cp .env.example .env.local   # API_ORIGIN mặc định http://localhost:8080
pnpm install
pnpm dev                     # http://localhost:3000
```

| Địa chỉ | Nội dung |
|---|---|
| http://localhost:3000 | Site công dân |
| http://localhost:3000/admin/login | Đăng nhập cán bộ / quản trị |
| http://localhost:8080/docs | Swagger UI (spec: `/docs/swagger.json`, health: `/api/health`) |
| http://localhost:8025 | Mailpit: xem email thông báo gửi cho công dân |
| http://localhost:15673 | RabbitMQ UI (`psms` / `psms`): exchange, queue, kết nối |
| http://localhost:8081/health | Health của notification-service |

Cổng dịch vụ docker (127.0.0.1):

| Dịch vụ | Cổng |
|---|---|
| PostgreSQL | 5434 |
| Redis | 6381 |
| Mailpit SMTP / giao diện web | 1025 / 8025 |
| RabbitMQ AMQP / giao diện web | 5673 / 15673 |

Các lệnh `make` khác:

```bash
make test              # go test -race cả 3 module (cần make up && make db-create, xem mục Test)
make cover             # như make test, kèm coverage từng package
make lint              # golangci-lint cả 3 module
make swag              # sinh lại Swagger từ annotation trên handler
make gen-api           # sinh lại frontend/src/lib/api-types.ts từ Swagger (chạy sau make swag)
make keygen            # sinh cặp khóa Ed25519 ký access token (in JWT_PRIVATE_KEY= và JWT_PUBLIC_KEY=)
make rl-reset          # xóa bộ đếm rate limit (key rate:rl:*) trong Redis của docker-compose
make migrate-new NAME=add_xxx   # tạo cặp file migration mới trong backend/migrations (SERVICE=notification: notification-service/migrations)
make migrate-goto V=12          # rollback có chủ đích về version 12 (cần DATABASE_URL; xem Số migration và rollback)
make run-notification  # chạy notification-service (cổng 8081)
make db-create         # tạo DB phụ cho volume postgres cũ (chạy lại được)
make mock              # mock API (Prism) từ backend/docs/swagger.json ở cổng 4010 (cần Node.js)
make erd               # sinh lại ảnh ERD từ khối Mermaid (cần Node.js)
make down              # dừng dịch vụ (giữ dữ liệu)
```

## Biến môi trường

Backend đọc `backend/.env` (mẫu: `backend/.env.example`); frontend đọc `frontend/.env.local` (mẫu: `frontend/.env.example`). Cột "Ví dụ" chỉ là giá trị mẫu cho máy local, đặt giá trị riêng khi deploy.

| Biến | Bắt buộc | Mặc định / ví dụ | Ý nghĩa |
|---|---|---|---|
| `PORT` | Không | `8080` | Cổng HTTP của API |
| `DATABASE_URL` | Có | `postgres://public_service:public_service@localhost:5434/public_service?sslmode=disable` | Kết nối PostgreSQL; thiếu thì app dừng ngay |
| `TEST_DATABASE_URL` | Chỉ khi chạy test | `postgres://…@localhost:5434/public_service_test?sslmode=disable` | DB riêng cho `make test` |
| `REDIS_URL` | Có | `redis://localhost:6381/0` | Redis giữ token đã đăng xuất, giới hạn đăng nhập, rate limit, giới hạn upload và cache danh mục công khai; không kết nối được thì app dừng |
| `TEST_REDIS_URL` | Chỉ khi chạy test | `redis://localhost:6381/15` | Redis DB riêng cho test |
| `RABBITMQ_URL` | Có | `amqp://psms:psms@localhost:5673/` | RabbitMQ nhận event từ relay outbox. Thiếu hoặc sai cú pháp thì API dừng lúc khởi động; broker tắt thì API vẫn chạy, event chờ trong bảng `outbox_events` và được gửi khi nối lại. Đã có `backend/.env` từ trước thì thêm biến này sau khi pull |
| `TEST_RABBITMQ_URL` | Chỉ khi chạy test | `amqp://psms:psms@localhost:5673/` | RabbitMQ cho test của API |
| `JWT_PRIVATE_KEY` | Có | không có mặc định; sinh bằng `make keygen` | Khóa ký access token (EdDSA / Ed25519), base64 của seed 32 byte. Chạy `make keygen`, dán dòng `JWT_PRIVATE_KEY=` vào `backend/.env`; dòng `JWT_PUBLIC_KEY=` in kèm là khóa công khai cho gateway WebSocket: dán vào `notification-service/.env` (cùng cặp với khóa ký của API). Mỗi môi trường một khóa riêng. Đổi khóa làm mọi người phải đăng nhập lại một lần |
| `ACCESS_TOKEN_TTL` | Không | `15m` | Hạn access token (chỉ đi qua header Bearer; frontend tự refresh bằng cookie refresh token) |
| `REFRESH_TOKEN_TTL` | Không | `168h` | Hạn mỗi refresh token (cookie `citizen_refresh` / `admin_refresh`), xoay vòng ở mỗi lần refresh |
| `REFRESH_FAMILY_MAX_AGE` | Không | `720h` | Tuổi tối đa của một chuỗi phiên tính từ lúc đăng nhập; quá hạn phải đăng nhập lại dù vẫn refresh liên tục |
| `APP_ALLOWED_ORIGINS` | Không | origin của `APP_BASE_URL` | Danh sách origin (cách nhau dấu phẩy) được gọi `/refresh` và `/logout` của công dân / cán bộ (chống CSRF; `/refresh` còn bắt header `X-Requested-With: psms`); request có `Origin` ngoài danh sách bị 403. Chỉ cần đặt khi frontend có thêm origin khác ngoài `APP_BASE_URL` |
| `SMTP_ADDR` | Không | `localhost:1025` | SMTP để API gửi email tài khoản mới (mật khẩu tạm; không đi qua outbox / RabbitMQ). Email thông báo hồ sơ do notification-service gửi bằng `SMTP_ADDR` riêng của nó (dev dùng Mailpit cho cả hai). Hiện không có TLS / auth: production phải dùng SMTP có TLS trước khi gửi mật khẩu tạm thật |
| `MAIL_FROM` | Không | `"Dịch vụ công <no-reply@dvc.local>"` | Người gửi email tài khoản mới |
| `APP_BASE_URL` | Không | `http://localhost:3000` | Gốc địa chỉ frontend để dựng link trong email (hồ sơ, đăng nhập); http/https, có host, không userinfo / query / fragment / khoảng trắng (bỏ `/` cuối), sai thì app dừng; dùng http với host khác localhost thì ghi WARN |
| `STORAGE_DIR` | Không | `./storage` (tức `backend/storage/`) | Thư mục lưu tệp tải lên |
| `MAX_UPLOAD_MB` | Không | `10` (khoảng 1-100) | Cỡ tối đa mỗi tệp tải lên (MB) |
| `COOKIE_SECURE` | Không | Mặc định `true`; local http đặt `false` | Cờ Secure của cookie đăng nhập; tên cũ `ADMIN_COOKIE_SECURE` vẫn được đọc khi chưa đặt biến mới |
| `TRUSTED_PROXIES` | Có khi `COOKIE_SECURE=true` | local để trống | Dải IP proxy được tin `X-Forwarded-For` khi đếm đăng nhập sai và rate limit, thường là IP server Next. `COOKIE_SECURE=true` mà trống thì API không khởi động; local trống thì chỉ WARN (xem [Rate limit và IP client](#rate-limit-và-ip-client)) |
| `RATE_LIMIT_PROFILE` | Không | `standard`; `.env.example` đặt `relaxed` | Bộ rate limit của login / register / refresh và chat cán bộ (gửi tin, danh bạ): `standard` khi deploy, `relaxed` (giới hạn ×100) cho dev và `make e2e` |
| `SUPER_ADMIN_EMAIL` | Nên đặt | `admin@dvc.local` | Email super admin đầu tiên (tạo khi chưa có); không đặt thì hệ thống chưa có tài khoản quản trị |
| `SUPER_ADMIN_PASSWORD` | Nên đặt | `change-me-to-a-strong-password` (chỉ là mẫu) | Mật khẩu super admin do người chạy tự đặt, nên từ 12 ký tự và không bắt đầu bằng `change-me` (nếu không app chỉ cảnh báo) |
| `DEFAULT_USER_PASSWORD` | Không | để trống | Mật khẩu gán cho tài khoản tạo bằng import CSV; trống, yếu hoặc còn là giá trị mẫu thì import tài khoản trả 503 |
| `SEED_DEMO` | Không | `true` trong `.env.example` | Tạo cán bộ, công dân và hồ sơ mẫu dùng chung mật khẩu `password123`; chỉ dùng dev / demo |
| `DIGEST_CRON` | Không | `*/5 7-9 * * *` | Lịch digest hồ sơ tồn đọng gửi manager: biểu thức cron 5 trường, giờ Việt Nam; sai cú pháp thì API không khởi động. Chỉ đổi khi demo, xem [Digest hồ sơ tồn đọng](#digest-hồ-sơ-tồn-đọng) |
| `DIGEST_STALE_DAYS` | Không | `3` | Số ngày không có thao tác thì hồ sơ `received` / `processing` bị coi là tồn đọng (1–60) |
| `API_ORIGIN` (frontend) | Có khi `pnpm build` | `http://localhost:8080` | Địa chỉ API mà Next chuyển tiếp `/api/*` tới; được ghi vào bản build, đổi thì build lại; `pnpm dev` thiếu thì dùng `http://localhost:8080` |
| `NEXT_PUBLIC_WS_URL` (frontend) | Không | `ws://localhost:8081/ws` | Địa chỉ WebSocket gateway mà **trình duyệt** nối thẳng tới (Next không chuyển tiếp WS). Để trống thì tắt realtime, thông báo vẫn cập nhật bằng polling. Được ghi vào bản build: đổi thì build lại |

Biến `E2E_BASE` của `make e2e` ghi ở mục [Test](#test).

notification-service đọc `notification-service/.env` (mẫu: `notification-service/.env.example`):

| Biến | Bắt buộc | Mặc định / ví dụ | Ý nghĩa |
|---|---|---|---|
| `PORT` | Không | `8081` | Cổng HTTP (`/health`) |
| `DATABASE_URL` | Có | `postgres://…@localhost:5434/notification_service?sslmode=disable` | DB riêng của service (không dùng DB của API); thiếu hoặc không kết nối được thì dừng |
| `RABBITMQ_URL` | Có | `amqp://psms:psms@localhost:5673/` | RabbitMQ; sai cú pháp thì dừng lúc khởi động, broker tắt thì service vẫn chạy và tự nối lại |
| `SMTP_ADDR` | Không | `localhost:1025` | SMTP gửi email thông báo (dev dùng Mailpit); chưa hỗ trợ TLS / auth |
| `MAIL_FROM` | Không | `"Dịch vụ công <no-reply@dvc.local>"` | Người gửi; domain của nó tạo `Message-ID` dạng `<event-id@domain>` (ổn định giữa các lần gửi lại để mail client nhận ra email trùng); domain phải là ASCII in được, không khoảng trắng / `<` / `>` / `@`, sai thì service không khởi động |
| `EMAIL_WORKERS` | Không | `4` (1..32) | Số worker gửi email song song. Mỗi worker giữ một kết nối DB trong lúc gửi SMTP (tối đa 10s) nên pool DB tự được nới lên ít nhất `EMAIL_WORKERS + 2` |
| `JWT_PUBLIC_KEY` | Có | không có mặc định; lấy từ `make keygen` | Khóa công khai Ed25519 (base64 32 byte) để kiểm access token ở gateway WebSocket; phải đúng cặp với `JWT_PRIVATE_KEY` của API. Chỉ kiểm được token, không ký được. Thiếu / sai thì service không khởi động |
| `REDIS_URL` | Có | `redis://localhost:6381/0` | PHẢI là Redis (cùng host:port và DB) của API: key thu hồi token do API ghi, gateway chỉ đọc; trỏ nhầm Redis / DB thì token đã đăng xuất / bị khóa vẫn được chấp nhận. Còn dùng đếm giới hạn upgrade theo IP |
| `WS_ALLOWED_ORIGINS` | Có | `http://localhost:3000` | Origin được mở WebSocket, cách nhau dấu phẩy; mỗi phần tử đúng dạng `scheme://host[:port]` (http / https, không đường dẫn, không `*`), khớp đủ scheme + host + cổng với header `Origin`. Rỗng, có `*` hoặc sai dạng thì service không khởi động |
| `TEST_DATABASE_URL` | Chỉ khi chạy test | `postgres://…@localhost:5434/notification_service_test?sslmode=disable` | DB test của service |
| `TEST_REDIS_URL` | Chỉ khi chạy test | `redis://localhost:6381/14` | Redis DB riêng cho test của service (CI dùng Redis service ở cổng 6381) |
| `TEST_RABBITMQ_URL` | Chỉ khi chạy test | `amqp://psms:psms@localhost:5673/` | RabbitMQ cho test (mỗi test dùng exchange / queue tên riêng) |

`JWT_PUBLIC_KEY`, `REDIS_URL`, `WS_ALLOWED_ORIGINS` là biến bắt buộc mới của notification-service: `notification-service/.env` có từ trước thì phải thêm cả ba (copy từ `.env.example`), nếu không service không khởi động.

Chạy hai instance gateway (mỗi instance giữ socket riêng và nhận đủ event, nên client nối instance nào cũng được thông báo): terminal thứ hai chạy `PORT=8082 make run-notification` (cùng `.env`; biến môi trường có sẵn thắng giá trị trong file); thử bằng cách đặt `NEXT_PUBLIC_WS_URL` của hai bản frontend (hoặc hai tab đã build lại) trỏ `:8081` và `:8082` rồi duyệt một hồ sơ: chuông cả hai phải cập nhật. Giao thức và giới hạn: [docs/api.md](docs/api.md#realtime-websocket).

## Tài khoản demo theo role

Chỉ có khi `SEED_DEMO=true`. Mật khẩu chung `password123`, chỉ dùng cho dev. Cán bộ đăng nhập bằng email ở `/admin/login`, công dân bằng CCCD ở `/login`.

| Role | Đăng nhập | Mật khẩu | Ghi chú |
|---|---|---|---|
| Super admin | `SUPER_ADMIN_EMAIL` (mẫu `admin@dvc.local`) | do người chạy đặt ở `SUPER_ADMIN_PASSWORD` | Toàn quyền; không thuộc phòng ban nào |
| Manager (trưởng phòng Công an phường) | `manager.congan@dvc.local` | `password123` | Duyệt hồ sơ cư trú |
| Staff (Công an phường) | `staff.congan1@dvc.local` | `password123` | Phụ trách các dịch vụ cư trú, như Đăng ký thường trú (`CT-TT`) |
| Manager (trưởng phòng Tư pháp - Hộ tịch) | `manager.tuphap@dvc.local` | `password123` | |
| Staff (Tư pháp - Hộ tịch) | `staff.tuphap1@dvc.local`, `staff.tuphap2@dvc.local` | `password123` | Phụ trách khai sinh, khai tử |
| Staff (Điện lực quận) | `staff.dienluc1@dvc.local`, `staff.dienluc2@dvc.local` | `password123` | Cùng phụ trách `EVN-CAPMOI`; phòng chưa có trưởng phòng |
| Manager chưa có phòng | `manager.dienluc@dvc.local` | `password123` | Dùng để thử đặt làm trưởng phòng Điện lực |
| Manager phải đổi mật khẩu | `manager.tuphap2@dvc.local` | `password123` | Bị đưa tới `/admin/change-password` ở lần đăng nhập đầu |
| Công dân | CCCD `001090012345` (Nguyễn Văn An) | `password123` | Có hồ sơ mẫu; hai công dân khác: `079195067890` (Trần Thị Bình), `048088001234` (Lê Minh Châu) |

Dữ liệu demo gồm 5 nhóm, 21 dịch vụ theo các nhóm dịch vụ công trên VNeID, 6 cơ quan (giấy tờ cần nộp là các trường file của form) và 8 hồ sơ mẫu đủ 5 trạng thái. Công an tỉnh, Xuất nhập cảnh và Sở Tư pháp chưa có cán bộ. Lệ phí, thời hạn trong dữ liệu demo không phải số chính thức. Công dân tự đăng ký tại `/register` (đăng ký xong tự đăng nhập).

Seed demo chỉ chạy khi DB chưa có phòng ban nào (kể cả đã xóa mềm). Muốn dữ liệu demo sạch thì dùng một DB mới (xem [Chuẩn bị trước demo](docs/demo-script.md#chuẩn-bị-trước-demo)).

## Test

```bash
make up && make db-create   # test cần postgres, redis, rabbitmq và các DB test
make test              # go test -race -count=1 cả backend, events, notification-service
make cover             # như make test, kèm coverage từng package
make lint              # gofmt + go vet + staticcheck... theo .golangci.yml ở gốc repo (cả 3 module)

cd frontend
pnpm format:check && pnpm lint && pnpm typecheck
API_ORIGIN=http://localhost:8080 pnpm build   # CI chạy thêm bước build
```

`make test` cần các database `public_service_test` và `notification_service_test`. Container postgres tạo chúng lúc khởi tạo volume mới (`docker/init-databases.sql`). Volume tạo từ trước thì chạy `make db-create`: chỉ tạo DB còn thiếu, không đụng dữ liệu đang có. (Không cần `docker compose down -v` cho việc này: lệnh đó xóa vĩnh viễn toàn bộ dữ liệu postgres, redis và rabbitmq.)

Test hợp đồng thư viện `notification-service/internal/libcompat` ghi lại hành vi Echo v5 / coder/websocket / amqp091-go / RabbitMQ 4 mà outbox (relay) và gateway WebSocket dựa vào; nâng version thư viện mà test này đỏ thì xem lại thiết kế trước khi sửa test (xem [RabbitMQ](#rabbitmq)).

Coverage (`make cover`): package `services` đạt 90.8%. Package `handlers` có số riêng thấp vì được kiểm qua test API của package `server`, không có test riêng.

E2E (luồng demo từ đăng ký công dân tới trả kết quả, rồi refresh / logout và chat nội bộ giữa staff và manager, 23 request khai báo trong `tests/hurl/demo_flow.hurl`, hurl báo thực thi nhiều hơn một vì có request tự thử lại):

```bash
make e2e               # cần hurl (brew install hurl)
```

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `E2E_BASE` | `http://localhost:8080` | Địa chỉ API, vd. `E2E_BASE=http://localhost:18080 make e2e` |
| `E2E_PASSWORD` | `password123` | Mật khẩu của công dân E2E và của cán bộ demo (`manager.congan@dvc.local`, `staff.congan1@dvc.local`) |

- Cần API đang chạy với `SEED_DEMO=true` và `RATE_LIMIT_PROFILE=relaxed` (E2E đăng nhập nhiều lần từ một IP, không kiểm 429), kèm notification-service đang chạy: hồ sơ chỉ tự trả kết quả khi nhận `notification.emailed`, không có thì bước chờ hết hạn. Dùng dịch vụ `CT-XACNHAN` và hai cán bộ demo ở trên.
- Nên trỏ `E2E_BASE` vào API cách ly (DB riêng): bước chat kiểm `unread-count` của `manager.congan` đúng 1 rồi 0, nên DB còn tin chưa đọc khác của manager này thì lệch.
- CCCD (12 số), email, SĐT được sinh ngẫu nhiên mỗi lần chạy nên chạy lại nhiều lần được. E2E không nằm trong CI.
- Chạy `hurl` bằng tay: bọc `cccd` và `phone` trong nháy kép, nếu không Hurl hiểu là số và bỏ số 0 đầu:

```bash
hurl --test --variable base=http://localhost:8080 --variable 'cccd="001234567890"' \
     --variable email=e2e@example.com --variable 'phone="0912345678"' --variable password=password123 \
     tests/hurl/demo_flow.hurl
```

## Ghi chú vận hành

- `make run` chạy các migration SQL trong `backend/migrations` (golang-migrate, ghi version vào bảng `schema_migrations`), seed trạng thái hồ sơ và super admin (`SUPER_ADMIN_EMAIL` / `SUPER_ADMIN_PASSWORD`); dữ liệu demo chỉ khi `SEED_DEMO=true`.
- Migration `000013` (bảng `refresh_tokens`) tự chạy khi API khởi động. Trước khi checkout nhánh cũ (chưa có migration này) trên cùng DB, đưa DB về version 12 bằng golang-migrate (`migrate -path backend/migrations -database <url pgx5://...> goto 12`, chạy down 000013 = xóa bảng `refresh_tokens`); đổi sang EdDSA cũng làm mọi phiên đang đăng nhập (token HS256) hết hiệu lực một lần.
- Redis giữ danh sách token đã đăng xuất nên phải chạy `maxmemory-policy noeviction` (như `docker-compose.yml`, `--maxmemory 128mb`): chính sách có eviction sẽ xóa các key này khi đầy bộ nhớ và token đã đăng xuất dùng lại được. Cache danh mục (`cache:catalog:*`, xem [docs/api.md](docs/api.md#cache-danh-mục-công-khai)) có TTL và số key mỗi version có trần; mỗi lần invalidate xóa nền key của mọi version cũ (Redis đầy thì xóa cả version đang dùng), phần sót tự hết hạn theo TTL. Container Redis tạo từ cấu hình cũ (64mb): `docker compose up -d redis` để tạo lại với cấu hình mới.
- API đọc `backend/.env`; tắt server thì API chờ email tài khoản mới đang gửi.
- Sau khi sửa annotation phải chạy `make swag` và commit kết quả (`backend/docs/docs.go`, `swagger.json`, `swagger.yaml`), nếu không CI sẽ fail. Sửa API xong chạy tiếp `make gen-api`; CI fail nếu `frontend/src/lib/api-types.ts` lệch với Swagger.
- Đổi schema: tạo migration mới, không sửa file đã merge. DB local tạo từ bản cũ (AutoMigrate, chưa có `schema_migrations`) thì phải tạo lại DB. Cách nhanh là `docker compose down -v && make up`, nhưng lệnh này **xóa toàn bộ dữ liệu** của postgres và redis trong docker-compose: chỉ chạy khi chắc chắn không cần dữ liệu cũ, hoặc tạo một database riêng và trỏ `DATABASE_URL` vào đó.
- Migration giữ advisory lock theo session: chạy thẳng vào PostgreSQL, không qua PgBouncer ở chế độ transaction.
- Tìm kiếm không dấu và index trigram cần extension `unaccent` / `pg_trgm` (migration 000008, 000009): user DB khi deploy cần quyền tạo extension.

### Rate limit và IP client

- Login, register và refresh có rate limit GCRA trên Redis (bảng giới hạn ở [docs/api.md](docs/api.md#rate-limit-route-xác-thực)); vượt thì 429 kèm `Retry-After`. Tự bị chặn khi thử ở local: `make rl-reset`.
- Trình duyệt gọi API qua rewrite `/api/*` của Next, nên API thấy mọi request đến từ IP của Next. Đã kiểm trên Next 16.4.6 (`proxy-request.js` gọi httpxy không bật `xfwd`; curl qua `localhost:3000/api/...` tới một upstream in header): không gửi `X-Forwarded-For` thì upstream không nhận header này; gửi `X-Forwarded-For: 1.2.3.4` thì upstream nhận nguyên `1.2.3.4`. Tức Next chuyển nguyên header client gửi và **không** thêm IP thật.
- Vì vậy local để `TRUSTED_PROXIES` trống (API dùng IP kết nối, mọi người chung một bucket theo IP; dùng `RATE_LIMIT_PROFILE=relaxed`). Khi deploy phải có proxy ngoài cùng (nginx / LB) trước Next tự ghi IP thật, vd. nginx `proxy_set_header X-Forwarded-For $remote_addr;` (hoặc `$proxy_add_x_forwarded_for`), rồi đặt `TRUSTED_PROXIES` = IP server Next. API lấy IP gần nhất không thuộc dải tin cậy trong `X-Forwarded-For`, nên IP giả client tự thêm ở đầu header không có tác dụng. `COOKIE_SECURE=true` mà thiếu `TRUSTED_PROXIES` thì API dừng lúc khởi động.
- API không tự biết proxy ngoài cùng có ghi `X-Forwarded-For` hay không: đặt `TRUSTED_PROXIES` mà thiếu proxy đó thì kẻ gian đổi XFF giả mỗi request là né được mọi giới hạn theo IP (chỉ còn bucket theo CCCD / email). Sau khi deploy phải kiểm một lần: gọi đăng nhập qua địa chỉ công khai với `-H 'X-Forwarded-For: 1.2.3.4'`, rồi xem dòng log request của API: trường `remote_ip` (IP API dùng để đếm) phải là IP thật của máy gọi, không phải `1.2.3.4`.

### Số migration và rollback

- `backend/migrations` và `notification-service/migrations` đánh số riêng (hai DB riêng). Số migration của nhánh chốt lúc rebase lên master trước khi merge: hai nhánh cùng tạo `000014_*` thì nhánh merge sau đổi số.
- CI chạy `scripts/check-migration-versions.sh` (chạy tay được: `scripts/check-migration-versions.sh origin/master`): fail khi trùng version, khi migration mới có version không lớn hơn version lớn nhất trên master, hoặc khi sửa / xóa / đổi tên file migration đã merge.
- Rollback có chủ đích: `DATABASE_URL=postgres://... make migrate-goto V=<N-1>` (thêm `SERVICE=notification` cho DB của service) chạy các file `.down.sql` sau version đó. Xem version hiện tại trong bảng `schema_migrations` trước, không "down 1" mù; với migration đã chạy trên DB có dữ liệu thật, ưu tiên viết migration mới tiến lên (vd. drop cột) thay vì chạy down.

### RabbitMQ

- `notification-service` giữ kết nối bằng `internal/rabbit`: tự nối lại (backoff 1s → 30s, có jitter; chỉ về 1s sau một kết nối sống ≥ 10s, nên broker đóng kết nối ngay sau khi nối thì không bị nối lại mỗi giây) và chạy lại hook (khai báo exchange / queue, sau này là consumer) sau mỗi lần nối. Không bật `Config.Recovery` của amqp091-go: tính năng tự phục hồi đó mới có từ v1.12 và còn được sửa lỗi qua từng bản; dùng amqp091-go v1.16.0.
- Khai báo topology: mỗi queue trên một channel riêng nên một queue có args lệch (broker trả `PRECONDITION_FAILED`, đóng channel) không chặn queue khác; lỗi log ERROR kèm args mong đợi. Queue phải bền hoặc exclusive: RabbitMQ 4 từ chối queue vừa không bền vừa không exclusive và đóng **cả kết nối** (lỗi 541).
- Publish của amqp091-go chỉ kiểm `ctx` trước khi ghi: broker treo (socket đầy) thì publish nghẽn bỏ qua hạn của `ctx`. Gỡ bằng `Connection.CloseDeadline(...)` (đặt hạn lên socket). Publish `mandatory` tới routing key không có queue: broker vẫn ack, và `basic.return` tới channel `NotifyReturn` trước ack (channel này phải có buffer, nếu không treo cả kết nối).

### Outbox (event sang RabbitMQ)

- API ghi event vào bảng `outbox_events` cùng transaction với thay đổi dữ liệu; relay nền trong API đẩy sang exchange `psms.events` (định dạng: [docs/api.md](docs/api.md#event-qua-rabbitmq)). RabbitMQ tắt chỉ làm event đến muộn, không mất, không chặn API. Giao at-least-once, consumer chống trùng theo `id`. Relay đọc outbox mỗi 500ms kể cả khi rỗng (không lùi khi rảnh) nên chuông, chat và email tới dưới 1s sau thao tác; lỗi publish mới lùi dần tới 5 phút.
- Relay khai báo các queue bền (`psms.email`, `psms.api.notification-emailed`) trước khi publish; khai báo lỗi (vd. args lệch) thì relay dừng publish tới khi sửa, `outbox_lag_seconds` tăng dần.
- Theo dõi: `outbox_lag_seconds` trong `GET /api/health` (tuổi event chờ lâu nhất, 0 = không còn; tăng mãi = relay kẹt); relay log WARN `outbox: event chờ publish quá lâu` khi lag > 5 phút. Xem row kẹt:

```sql
SELECT id, type, attempts, next_attempt_at, last_error, created_at
FROM outbox_events WHERE published_at IS NULL ORDER BY next_attempt_at LIMIT 20;
```

- Row đã publish bị xóa sau 7 ngày. Retry không giới hạn (lùi tối đa 5 phút giữa các lần): event của type bền chờ tới khi queue nhận được tạo.
- `outbox_events.payload` của `notification.created` chứa email người nhận và họ tên (khi công dân bật nhận email) tới khi janitor xóa row đã publish (7 ngày); message trên RabbitMQ cũng vậy.
- Rollback tính năng: revert PR rồi đưa DB về version 13: `DATABASE_URL=postgres://... make migrate-goto V=13` (down 000014 = xóa bảng `outbox_events`, event chưa gửi sẽ mất).

### Digest hồ sơ tồn đọng

- Mỗi sáng API (cron nội bộ, mọi instance đều chạy) gửi mỗi manager một email + một toast realtime tóm tắt hồ sơ tồn đọng trong phạm vi của họ (`events.digest.created`: [docs/api.md](docs/api.md#event-qua-rabbitmq); định nghĩa tồn đọng, bảng `digest_runs`: [docs/database-erd.md](docs/database-erd.md#digest_runs--dấu-mốc-digest-hồ-sơ-tồn-đọng-migration-000016)). Cần notification-service chạy để email được gửi.
- Khung mặc định `*/5 7-9 * * *` (giờ VN): tick mỗi 5 phút từ 07:00 đến 09:55. Mỗi ngày chỉ đúng một lượt dù nhiều instance; lượt đầu lỗi (DB chập chờn, deploy lúc 07:00) thì tick sau tự chạy bù.
- 10:00 mà chưa có lượt nào của ngày đó thì API log ERROR `digest hồ sơ tồn đọng chưa chạy hôm nay`. Cảnh báo này là lịch cố định 10:00, chỉ đúng với khung mặc định; đổi `DIGEST_CRON` thì cảnh báo vẫn bắn lúc 10:00.
- Chạy lại một ngày (vd. gửi lại sau sự cố): xóa dòng của ngày đó rồi đợi tick kế tiếp trong khung giờ: `DELETE FROM digest_runs WHERE run_date = '2026-11-30';`
- Demo: đặt `DIGEST_CRON="* * * * *"` (mỗi phút) rồi khởi động lại API; ngày đã có dòng `digest_runs` thì xóa dòng đó trước.

### Email qua notification-service

Luồng: API ghi `notification.created` kèm `email{deliver,to,full_name,url}` vào outbox → relay → queue `psms.email` → notification-service gửi SMTP → publish `notification.emailed` → API ghi `notifications.emailed_at` (chỉ khi còn NULL) và tự trả kết quả hồ sơ approved / rejected. Định dạng event, queue: [docs/api.md](docs/api.md#event-qua-rabbitmq); bảng: [docs/database-erd.md](docs/database-erd.md).

- **Xử lý mỗi message:** hỏng / type lạ / payload không hợp lệ (vd. ký tự NUL) / người nhận không hợp lệ → thẳng DLQ `psms.email.dlq` (header `x-park-reason`, log ERROR); lỗi dữ liệu từ DB khi claim / ghi `email_deliveries` (SQLSTATE 22xxx / 23xxx) cũng vào DLQ thay vì thử lại mãi. Lý do park và `last_error` không chứa địa chỉ người nhận. Claim `processed_events` (consumer `email`) chống trùng. Lỗi SMTP → retry sau 1 phút → 5 phút → 30 phút (header `x-retry`, log WARN) rồi DLQ + `email_deliveries` status `dead`: khoảng 36 phút mới vào DLQ, kể cả lỗi 5xx vĩnh viễn. Lỗi hạ tầng (DB, broker) lùi 1s → 30s và trả message về queue, không tốn lượt retry. Thành công: ghi `email_deliveries` `sent` + publish `notification.emailed` (chờ confirm) rồi mới ack; message trùng thì phát lại `notification.emailed`.
- **Queue** (bền, khai báo ở cả bên publish lẫn consume): `psms.email`, `psms.email.retry.1m` / `.5m` / `.30m` (TTL, dead-letter về `psms.email`, không consumer), `psms.email.dlq`, `psms.api.notification-emailed`.
- **Xem DLQ:** RabbitMQ UI http://localhost:15673 (vhost `/`, queue `psms.email.dlq`) hoặc `email_dlq_depth` ở `GET :8081/health`.
- **Gửi lại DLQ:** sửa nguyên nhân (vd. SMTP hồi phục) rồi `make dlq-redrive`: chuyển tối đa số message DLQ đo lúc bắt đầu về `psms.email`, bỏ header `x-retry` và `x-park-reason`. Nên chạy khi consumer email đang dừng, nếu không message bị park trong lúc chạy có thể ở lại DLQ.
- **Email trùng:** at-least-once nên có thể gửi 2 lần khi SMTP đã nhận nhưng phản hồi timeout, hoặc crash / commit lỗi sau khi SMTP thành công; message bị DB từ chối ghi `email_deliveries` sau khi đã gửi cũng vào DLQ, redrive nó sẽ gửi lại. Hai bản trùng của một event chạy song song mà lần gửi đầu lỗi thì tạo hai chuỗi retry (nhân đôi số lần thử), nhưng claim vẫn chỉ cho gửi một email. `Message-ID` ổn định nên mail client nhận ra trùng.
- **Rollback code:** revert PR rồi đưa DB của service về version 1: `make migrate-goto SERVICE=notification V=1` (down 000002 = xóa `email_deliveries`; cần `DATABASE_URL` của DB service như mục trên).
- **Dữ liệu cá nhân:** `email_deliveries` lưu email người nhận, subject, `message_id`, status, attempts, `last_error` (địa chỉ người nhận đã được che khỏi lỗi SMTP; không lưu thân email); `processed_events` dọn sau 30 ngày. Email tài khoản mới do API gửi thẳng qua SMTP, không đi qua outbox / RabbitMQ nên mật khẩu tạm không vào các nơi này.

### Khi migration bị dirty

Migration lỗi giữa chừng (vd. dữ liệu cũ vi phạm ràng buộc mới) thì `schema_migrations.dirty = true` và app không khởi động cho tới khi xử lý:

1. Đọc lỗi trong log (có tên ràng buộc / index), sửa dữ liệu hoặc sửa file migration chưa merge.
2. Nếu migration đã chạy dở một phần thì tự hoàn tác phần đó (mỗi file chạy trong 1 transaction nên thường không có).
3. Đánh dấu version cuối chạy thành công: `DATABASE_URL=postgres://... make migrate-force V=<version>` rồi `make run` (DB của notification-service: thêm `SERVICE=notification`, rồi `make run-notification`).

Ví dụ migration `000004` (SĐT bắt buộc, email/SĐT duy nhất): DB local có công dân thiếu SĐT hoặc trùng email/SĐT thì migration lỗi và dirty. Sửa dữ liệu rồi `make migrate-force V=3` và `make run`; hoặc, nếu bỏ được dữ liệu cũ, tạo lại DB như cảnh báo ở trên.

## Ghi chú frontend

- Next chuyển tiếp `/api/*` sang API (`API_ORIGIN`) nên trình duyệt chỉ thấy một origin: cookie đăng nhập httpOnly dùng được, không cần CORS. Dùng mock Prism: `make mock` rồi đặt `API_ORIGIN=http://localhost:4010`.
- `API_ORIGIN` bắt buộc khi `pnpm build`; thiếu thì build dừng. Chỉ `pnpm dev` mới mặc định `http://localhost:8080`.
- Format bằng Prettier (`.prettierrc.json`, rộng 120 cột; `pnpm format` để sửa, CI chạy `pnpm format:check`); bỏ qua code sinh tự động (`api-types.ts`) và component chép từ shadcn CLI (`src/components/ui/`, xem `.prettierignore`).
- Đường dẫn trang quản trị gom ở `src/lib/admin-paths.ts`; mô tả hành vi từng trang: [docs/frontend.md](docs/frontend.md).

## Demo và đối chiếu requirement

- Kịch bản demo 15 phút trên site công dân và trang quản trị, kèm endpoint Swagger dự phòng: [docs/demo-script.md](docs/demo-script.md).
- Đối chiếu từng mục requirement với endpoint, trang UI và test, kèm các điểm ngoài phạm vi / khác requirement: [docs/requirement-traceability.md](docs/requirement-traceability.md).
