# Kịch bản demo 15 phút

Demo trên giao diện thật: site công dân (`http://localhost:3000`), trang quản trị (`http://localhost:3000/admin/login`) và các công cụ phía sau (Mailpit, RabbitMQ UI, `curl`, `psql`). Mỗi bước có tài khoản, thao tác, lệnh và kết quả mong đợi; endpoint Swagger (`http://localhost:8080/docs`) là đường dự phòng khi UI trục trặc. Tài khoản demo: [README](../README.md#tài-khoản-demo-theo-role). Đối chiếu requirement: [requirement-traceability.md](requirement-traceability.md).

Mục lục: [Chuẩn bị](#chuẩn-bị-trước-demo) · [Dùng Swagger dự phòng](#dùng-swagger-dự-phòng) · [Kịch bản theo mốc thời gian](#kịch-bản-theo-mốc-thời-gian) · [Phụ lục quản trị](#phụ-lục-nếu-còn-thời-gian-quản-trị-import--export) · [Sau demo](#sau-demo)

## Chuẩn bị trước demo

Mọi lệnh `make` chạy từ thư mục gốc repo. Chạy theo [README](../README.md#chạy-local-dưới-10-phút):

1. `cp backend/.env.example backend/.env` (đặt `SUPER_ADMIN_PASSWORD`, `DEFAULT_USER_PASSWORD`; giữ `SEED_DEMO=true`, `RATE_LIMIT_PROFILE=relaxed`), `make up`, `make db-create`, `make keygen`: dán dòng `JWT_PRIVATE_KEY=` vào `backend/.env`, dòng `JWT_PUBLIC_KEY=` vào `notification-service/.env` (copy từ `.env.example`). Bước keygen + cấu hình này được diễn lại ở phút 0:00 nên chụp sẵn màn hình hoặc chạy lại `make keygen` cho khóa mới khi trình bày (không dùng khóa vừa in nếu đã có khóa chạy).
2. Seed demo chỉ chạy khi DB chưa có phòng ban nào (kể cả đã xóa mềm). Muốn dữ liệu sạch cho buổi demo, **tạo một database mới** rồi chạy API trỏ vào đó; cách này không đụng dữ liệu đang dùng: `docker compose exec postgres psql -U public_service -c 'CREATE DATABASE public_service_demo'`, rồi `DATABASE_URL='postgres://public_service:public_service@localhost:5434/public_service_demo?sslmode=disable' make run` (biến môi trường được ưu tiên hơn `backend/.env`). Các lệnh `psql` bên dưới đổi `-d public_service` thành `-d public_service_demo` nếu dùng DB này. Chỉ khi chắc chắn bỏ được toàn bộ dữ liệu local mới dùng `docker compose down -v` (lệnh **xóa vĩnh viễn** dữ liệu postgres, redis, rabbitmq của docker-compose).
3. Ba terminal chạy sẵn: `make run` (API, cổng 8080), `make run-notification` (cổng 8081, cũng là WebSocket gateway), `cd frontend && pnpm dev` (cổng 3000). Kiểm: `curl localhost:8080/api/health` có `"outbox_lag_seconds":0`; `curl localhost:8081/health` có `"status":"ok"`.
4. Mở sẵn 4 cửa sổ ẩn danh (hoặc 4 profile): công dân, staff `staff.congan1@dvc.local`, manager `manager.congan@dvc.local`, super admin; cùng các tab Mailpit `http://localhost:8025` và RabbitMQ UI `http://localhost:15673` (`psms` / `psms`). Staff và manager đăng nhập sẵn ở `/admin/login` và để tab đó mở suốt buổi (các bước chat, khóa tài khoản và digest dựa vào socket đang mở).
5. Chuẩn bị tệp PDF nhỏ (≤ 10 MB), vd. `tests/hurl/fixtures/sample.pdf`.
6. Nộp trước **hồ sơ B** để dùng ở phút 6:30: công dân demo (`001090012345` / `password123`) nộp một hồ sơ "Xác nhận thông tin về cư trú" (`CT-XACNHAN`), staff chuyển hồ sơ đó cho `manager.congan` nhưng **chưa duyệt**. Hồ sơ A (nộp trực tiếp ở phút 2:30) dùng cho phần chính.
7. Dịch vụ xuyên suốt là `CT-XACNHAN` (Công an phường). Cán bộ phụ trách duy nhất là `staff.congan1` nên hồ sơ luôn tự giao cho người này; **không đổi cán bộ phụ trách của dịch vụ này** (`make e2e` và kịch bản dựa vào đó).

## Dùng Swagger dự phòng

- Đăng nhập bằng endpoint tương ứng ở Swagger, copy trường `access_token`, bấm **Authorize** và nhập `Bearer <access_token>` (access token sống 15 phút: hết hạn thì đăng nhập lại). Token công dân và cán bộ khác nhau; dùng một tab Swagger cho mỗi vai.
- Công dân: `POST /api/auth/login` (CCCD + mật khẩu). Cán bộ: `POST /api/admin/auth/login` (email + mật khẩu).

## Kịch bản theo mốc thời gian

### 0:00 - 1:00 Mở đầu, khóa ký và cấu hình

- Nói ngắn: Go API + Next.js + notification-service (email, WebSocket) nối với nhau qua outbox / RabbitMQ; sơ đồ ở [README](../README.md#kiến-trúc).
- **Lệnh:** `make keygen`. **Kết quả:** in hai dòng `JWT_PRIVATE_KEY=…` và `JWT_PUBLIC_KEY=…`. Chỉ API giữ khóa riêng (ký access token EdDSA); notification-service chỉ có khóa công khai nên kiểm được token nhưng không ký được.
- Mở `backend/.env` và `notification-service/.env` cho thấy hai khóa cùng cặp; `frontend/.env.local` có `API_ORIGIN` và `NEXT_PUBLIC_WS_URL`. Mở Swagger `/docs` một lần.

### 1:00 - 2:30 Đăng nhập hai tab: refresh token

- **Tài khoản:** công dân `001090012345` / `password123` ở `/login`.
- **UI:** đăng nhập ở tab 1, mở tab 2 cùng cửa sổ. Mở DevTools > Network ở cả hai tab, tải lại tab 2.
- **Kết quả mong đợi:** mỗi lần mở / tải lại tab có một `POST /api/auth/refresh` trả 200 (bootstrap bằng cookie), không bị đăng xuất; tab 1 vẫn hoạt động (hai tab dùng `navigator.locks` nên không tranh nhau xoay token). DevTools > Application: cookie `citizen_refresh` là HttpOnly, `localStorage` / `sessionStorage` không có token. Muốn thấy refresh tự động giữa chừng thì chạy API với `ACCESS_TOKEN_TTL=1m` từ đầu và chờ một phút.
- **Swagger dự phòng:** `POST /api/auth/login`, `POST /api/auth/refresh` (cần header `X-Requested-With: psms`, thiếu thì 403).

### 2:30 - 4:00 Công dân nộp hồ sơ A

- **UI:** `/` gõ tìm "xac nhan" (không cần dấu), mở "Xác nhận thông tin về cư trú" > "Nộp hồ sơ trực tuyến" (`/services/:id/apply`): nhập "Mục đích xác nhận", chọn tệp PDF cho "Tờ khai thay đổi thông tin cư trú (CT01)", bấm "Nộp hồ sơ". Ghi lại mã `HS-YYYYMMDD-NNNNNN`.
- **Kết quả:** chuông ở header tăng ngay (thông báo "đã được tiếp nhận"); Mailpit có email xác nhận.
- **Swagger dự phòng:** `GET /api/services?q=CT-XACNHAN`, `POST /api/applications` (multipart: `service_type_id`, `form_data` = `{"purpose":"...","ct01_form":"file_1"}`, `file_1`; header `Idempotency-Key` là UUID).

### 4:00 - 5:00 Staff chuyển hồ sơ cho trưởng phòng

- **Tài khoản:** `staff.congan1@dvc.local`.
- **UI:** `/admin/applications` tab "Đang xử lý": hồ sơ A in đậm kèm nhãn "Mới"; mở hồ sơ, bấm "Chuyển hồ sơ", chọn trưởng phòng, nhập tin nhắn nội bộ, xác nhận.
- **Swagger dự phòng:** `GET /api/admin/applications/forward-recipients`, `POST /api/admin/applications/{id}/forward` (`{"to_staff_account_id":<id>,"message":"..."}`).

### 5:00 - 6:30 Manager duyệt: chuông tức thì và email HTML

- **Tài khoản:** `manager.congan@dvc.local`; để cửa sổ công dân hiện cạnh bên, đang mở trang bất kỳ.
- **UI:** mở hồ sơ A, bấm "Duyệt", nhập ghi chú kết quả, bấm "Duyệt hồ sơ".
- **Kết quả mong đợi:** chuông của công dân tăng gần như ngay (< 1 giây, không tải lại trang, qua WebSocket); Mailpit có email HTML kết quả với nút "Xem hồ sơ"; vài giây sau hồ sơ tự "đã trả kết quả" (nút "Trả kết quả" ẩn, dòng thời gian có "Tự động trả kết quả sau khi gửi email cho công dân"). Giải thích: duyệt ghi thông báo + event vào outbox trong cùng transaction; relay > RabbitMQ > notification-service gửi email > publish `notification.emailed` > API ghi `emailed_at` và tự trả kết quả.
- **Swagger dự phòng:** `POST /api/admin/applications/{id}/approve` (`{"note":"..."}`), `GET /api/admin/applications/{id}`, `GET /api/me/applications/{code}`.

### 6:30 - 8:00 Tắt rồi bật notification-service: email bù

- **Lệnh:** Ctrl+C ở terminal `make run-notification` (dừng êm, dưới 15 giây). Manager duyệt hồ sơ B (đã chuẩn bị).
- **Kết quả khi tắt:** duyệt vẫn 200; Mailpit chưa có email mới; chuông công dân không tức thì (socket đã rớt, chỉ còn polling 60 giây). RabbitMQ UI > Queues: `psms.email` có 1 message "Ready", API vẫn chạy (`curl localhost:8080/api/health` giữ `outbox_lag_seconds` thấp vì relay đã publish xong).
- **Lệnh:** `make run-notification`. **Kết quả khi bật lại:** vài giây sau Mailpit nhận email của hồ sơ B, `psms.email` về 0, hồ sơ B tự "đã trả kết quả", chuông công dân cập nhật khi socket nối lại. Không mất, không gửi trùng (consumer chống trùng theo `processed_events`).

### 8:00 - 9:00 Chat nội bộ realtime

- **Tài khoản:** staff và manager ở hai cửa sổ cạnh nhau.
- **UI:** staff mở hồ sơ A > panel "Trao đổi nội bộ", gõ một tin rồi Enter. Manager (đang ở trang bất kỳ) thấy badge "Tin nhắn" ở sidebar nhảy lên 1 trong < 1 giây; vào `/admin/messages` thấy tin, mở thread thì badge về 0. Staff Tư pháp (`staff.tuphap1@dvc.local`) không thấy hồ sơ nên không thấy panel chat.
- **Swagger dự phòng:** `POST /api/admin/applications/{id}/chat-thread`, `POST /api/admin/chat/threads/{id}/messages` (`{"body":"..."}`), `GET /api/admin/chat/unread-count` (`{"total":1}`), `PUT /api/admin/chat/threads/{id}/read` (`{"last_read_message_id":<id>}`, 204).

### 9:00 - 10:00 Khóa tài khoản cán bộ đang mở trang quản trị

- **Tài khoản:** super admin ở `/admin/users/staff`; staff `staff.congan1` giữ tab `/admin` đang mở, DevTools > Network > WS mở sẵn.
- **UI:** mở `staff.congan1`, bấm "Khóa" > "Khóa tài khoản".
- **Kết quả mong đợi:** tab staff bị đưa ra `/admin/login` trong vài giây không cần thao tác; socket đóng với mã 4003 (API ghi event `account.sessions_revoked`, gateway đóng mọi socket cũ hơn mốc thu hồi). Đăng nhập lại `staff.congan1` bị từ chối (khóa). Mở khóa lại ngay bằng nút "Mở khóa" để các bước sau còn dùng được (đăng nhập lại ở cửa sổ staff).

### 10:00 - 11:15 Rate limit đăng nhập (profile `standard`)

- **Lệnh:** Ctrl+C API rồi `RATE_LIMIT_PROFILE=standard make run`. Rồi ở terminal khác:

```bash
for i in $(seq 1 15); do
  curl -s -o /dev/null -w "%{http_code} " -X POST localhost:8080/api/auth/login \
    -H 'Content-Type: application/json' \
    -d "{\"citizen_id_number\":\"$(printf '%012d' "$i")\",\"password\":\"sai\"}"
done; echo
```

- **Kết quả mong đợi:** khoảng 10 mã `401` đầu rồi `429` (bucket `login_ip_citizen`: 20 / phút, dồn tối đa 10). Dùng CCCD khác nhau mỗi lần để không dính giới hạn theo tài khoản. Đăng nhập đúng ngay sau đó (`001090012345`) cũng bị 429 kèm `Retry-After` vì IP đang bị chặn (GCRA hồi mỗi 3 giây một lượt).
- **Lệnh:** `make rl-reset`. **Kết quả:** đăng nhập đúng lại thành công (200). Header `X-RateLimit-*` có ở mọi response của route này.

### 11:15 - 12:00 Cache danh mục: header X-Cache

- **Lệnh** (API vừa khởi động lại nên version cache đã tăng; một tab trình duyệt đang mở có thể đã nạp danh mục nên `/api/service-categories` có khi đã là HIT ngay lần đầu, vì vậy dùng trang dịch vụ với size chưa ai gọi để thấy MISS rồi HIT):

```bash
curl -si 'localhost:8080/api/services?page=1&size=20' | grep -i '^x-cache'    # lần 1: X-Cache: MISS
curl -si 'localhost:8080/api/services?page=1&size=20' | grep -i '^x-cache'    # lần 2: X-Cache: HIT
curl -si 'localhost:8080/api/services?page=1&size=100' | grep -i '^x-cache'   # key khác: MISS rồi HIT
curl -si 'localhost:8080/api/services?page=1&size=7' | grep -i '^x-cache'     # size khác: luôn MISS
docker compose exec -T redis redis-cli --scan --pattern 'cache:catalog:*'
```

- **Kết quả mong đợi:** mỗi key mới MISS rồi HIT; Redis có các key `cache:catalog:v<n>:…`. Danh sách dịch vụ chỉ cache khi `size` là mặc định hoặc tối đa (20 / 100) và `page` ≤ 10; size khác, trang sau và `q=...` luôn đọc DB. Super admin sửa một dịch vụ ở `/admin/service-types` thì lần đọc kế tiếp lại là MISS (version tăng).

### 12:00 - 13:30 Digest hồ sơ tồn đọng

- **Lệnh:** Ctrl+C API rồi `DIGEST_CRON="* * * * *" make run` (chạy mỗi phút). Nếu hôm nay đã có dòng `digest_runs` thì xóa để được chạy lại:

```bash
docker compose exec -T postgres psql -U public_service -d public_service \
  -c "DELETE FROM digest_runs WHERE run_date = (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date;"
```

- **Kết quả mong đợi:** trong tối đa một phút, tab manager hiện toast "Có N hồ sơ tồn đọng quá 3 ngày" kèm nút "Xem hồ sơ", Mailpit có email digest gửi `manager.congan@dvc.local`; `SELECT * FROM digest_runs;` có đúng một dòng của hôm nay (chỉ một lượt mỗi ngày dù chạy nhiều instance). Hồ sơ mẫu của seed được tạo từ 2026-10-20 nên đã quá hạn; nếu manager không có hồ sơ `received` / `processing` nào quá hạn thì không có digest (đổi `DIGEST_STALE_DAYS=1` hoặc lùi `submitted_at` và ngày của dòng `application_histories` của một hồ sơ bằng `UPDATE`, rồi xóa dòng `digest_runs` lại).
- Nhắc: mặc định `*/5 7-9 * * *`, cảnh báo log ERROR lúc 10:00 nếu chưa chạy ([README](../README.md#digest-hồ-sơ-tồn-đọng)). Sau demo khởi động lại API không đặt `DIGEST_CRON`.

### 13:30 - 14:30 RabbitMQ: DLQ và redrive

- **UI:** RabbitMQ UI > Queues > `psms.email` > "Publish message": payload `{"not":"an event"}` > Publish (message hỏng giả lập một email không gửi được).
- **Kết quả mong đợi:** consumer đưa message vào `psms.email.dlq` ngay; `curl localhost:8081/health` có `"email_dlq_depth":1`; mở `psms.email.dlq` > "Get messages" thấy header `x-park-reason` ("message không hợp lệ: type lạ …"). Lỗi SMTP thật mới đi thang retry 1 phút / 5 phút / 30 phút (`psms.email.retry.*`) trước khi vào DLQ.
- **Lệnh:** `make dlq-redrive`. **Kết quả:** in `đã chuyển 1 message từ DLQ về psms.email`; message hỏng bị park lại ngay vì lỗi nằm ở chính nó (với email lỗi vì SMTP đã hồi phục thì sẽ được gửi). Dọn: UI > `psms.email.dlq` > Purge Messages.

### 14:30 - 15:00 Chốt: E2E và đối chiếu requirement

- **Lệnh:** `make e2e` (cần `hurl`; API phải `SEED_DEMO=true` và `RATE_LIMIT_PROFILE=relaxed`, notification-service đang chạy; nên trỏ `E2E_BASE` vào API cách ly). Chạy `tests/hurl/demo_flow.hurl`: đăng ký, nộp hồ sơ, chuyển, duyệt, tự trả kết quả, refresh / logout, chat staff - manager; CCCD, email, SĐT sinh ngẫu nhiên nên chạy lại nhiều lần được.
- Kết luận: đối chiếu từng mục requirement ở [requirement-traceability.md](requirement-traceability.md), kèm các điểm ngoài phạm vi (eID; realtime chỉ ở chuông thông báo, chat và digest, phần còn lại polling).

## Phụ lục (nếu còn thời gian): quản trị, import / export

- **Super admin:** `/admin/users/citizens`, `/admin/users/staff` (tìm, khóa / mở khóa), `/admin/departments`, `/admin/service-types`, `/admin/activity-logs` (lọc theo `application.approve`, `auth.login`; nút "Xóa log cũ" chỉ cho ngày cách hôm nay từ 30 ngày và xóa vĩnh viễn: chỉ bấm trên DB demo), `/admin/import-export` (Export CSV mở bằng Excel hiển thị đúng tiếng Việt; Import: "Tải file mẫu", thêm một dòng rồi Import; import tài khoản cần `DEFAULT_USER_PASSWORD` mạnh, nếu không API trả 503).
- **Manager:** tab "Tất cả" ở `/admin/applications` > "Export CSV". Staff không có quyền duyệt (nút "Duyệt" không hiện; gọi API trả 403).
- **Yêu cầu bổ sung:** staff bấm "Yêu cầu bổ sung" ở hồ sơ mới, công dân nộp bổ sung ở `/applications/:code`: `POST /api/admin/applications/{id}/request-supplement`, `POST /api/me/applications/{code}/supplements`.

## Sau demo

- Hồ sơ, công dân và log tạo ra trong buổi demo nằm lại trong DB. Muốn lặp lại với dữ liệu sạch, dùng một database mới như mục [Chuẩn bị](#chuẩn-bị-trước-demo) (không xóa DB đang dùng).
- Khởi động lại API không đặt `RATE_LIMIT_PROFILE` / `DIGEST_CRON` để về cấu hình trong `backend/.env`.
- Mật khẩu `password123` của tài khoản demo chỉ dành cho dev; không bật `SEED_DEMO` ở môi trường thật.
