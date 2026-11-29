# Kịch bản demo 15 phút

Demo trên giao diện thật: site công dân (`http://localhost:3000`) và trang quản trị (`http://localhost:3000/admin/login`). Mỗi bước có tài khoản dùng, thao tác trên UI và endpoint Swagger dự phòng (`http://localhost:8080/docs`) để dùng khi UI trục trặc hoặc khi cần chứng minh API. Tài khoản demo: [README](../README.md#tài-khoản-demo-theo-role). Đối chiếu requirement: [requirement-traceability.md](requirement-traceability.md).

Mục lục: [Chuẩn bị](#chuẩn-bị-trước-demo) · [Dùng Swagger dự phòng](#dùng-swagger-dự-phòng) · [Kịch bản theo mốc thời gian](#kịch-bản-theo-mốc-thời-gian) · [Sau demo](#sau-demo)

## Chuẩn bị trước demo

1. Chạy theo README: `make up`, `make run`, `pnpm dev` trong `frontend/`. Cần `SEED_DEMO=true` trong `backend/.env` để có cán bộ, công dân và hồ sơ mẫu (mật khẩu chung `password123`, chỉ dùng dev).
2. Seed demo chỉ chạy khi DB chưa có phòng ban nào (kể cả đã xóa mềm). Muốn dữ liệu sạch cho buổi demo, **tạo một database mới** rồi chạy API trỏ vào đó; cách này không đụng dữ liệu đang dùng. Ví dụ: `docker compose exec postgres psql -U public_service -c 'CREATE DATABASE public_service_demo'`, sau đó `DATABASE_URL='postgres://public_service:public_service@localhost:5434/public_service_demo?sslmode=disable' make run` (biến môi trường được ưu tiên hơn `backend/.env`; đặt `SEED_DEMO=true` như trên). Chỉ khi chắc chắn bỏ được toàn bộ dữ liệu local mới dùng `docker compose down -v` (lệnh **xóa vĩnh viễn** dữ liệu postgres và redis của docker-compose); không chạy lệnh này trên DB đang dùng.
3. Mở sẵn 4 cửa sổ trình duyệt ẩn danh (hoặc 4 profile) để giữ song song 4 phiên: công dân, staff, manager, super admin. Cookie đăng nhập của công dân và cán bộ là hai cookie khác nhau nhưng cùng origin, dùng chung một cửa sổ dễ nhầm.
4. Chạy notification-service (`make run-notification`) trước khi demo: email thông báo do service này gửi (mặc định `EMAIL_TRANSPORT=queue`; không chạy thì email không tới Mailpit, hoặc đặt `EMAIL_TRANSPORT=memory` cho API). Service này cũng là WebSocket gateway nên `notification-service/.env` cần `JWT_PUBLIC_KEY`, `REDIS_URL` (Redis của API), `WS_ALLOWED_ORIGINS` (xem [README](../README.md#biến-môi-trường)); frontend dùng `NEXT_PUBLIC_WS_URL` (build lại nếu đổi). Mở sẵn Mailpit `http://localhost:8025` để xem email thông báo (HTML, có nút "Xem hồ sơ") và email thông tin đăng nhập khi super admin tạo tài khoản.
5. Chuẩn bị một tệp PDF nhỏ (≤ 10 MB) để nộp, vd. `tests/hurl/fixtures/sample.pdf`.
6. Demo đăng nhập nhiều lần mà bị 429 thì `make rl-reset` (xóa bộ đếm rate limit); `.env.example` đã đặt `RATE_LIMIT_PROFILE=relaxed` nên thường không gặp.
7. Kiểm nhanh: `curl http://localhost:8080/api/health` trả OK; đăng nhập thử `manager.congan@dvc.local` / `password123`.
8. Super admin: dùng `SUPER_ADMIN_EMAIL` và mật khẩu `SUPER_ADMIN_PASSWORD` bạn đã đặt trong `backend/.env`.

## Dùng Swagger dự phòng

- Đăng nhập bằng endpoint tương ứng ở Swagger, copy trường `access_token` trong kết quả, bấm **Authorize** và nhập `Bearer <access_token>` (access token chỉ sống 15 phút: hết hạn thì đăng nhập lại). Token công dân và token cán bộ khác nhau: đổi token khi đổi vai.
- Công dân: `POST /api/auth/login` (CCCD + mật khẩu). Cán bộ: `POST /api/admin/auth/login` (email + mật khẩu).
- Khuyên dùng một tab Swagger cho mỗi vai, hoặc Authorize lại khi đổi vai.

## Kịch bản theo mốc thời gian

Dịch vụ dùng xuyên suốt: **Xác nhận thông tin về cư trú** (`CT-XACNHAN`, cơ quan Công an phường). Cán bộ phụ trách duy nhất là `staff.congan1` nên hồ sơ luôn tự giao cho người này; trưởng phòng là `manager.congan`. **Không đổi cán bộ phụ trách của dịch vụ này** (E2E `make e2e` và kịch bản demo đều dựa vào việc chỉ `staff.congan1` phụ trách `CT-XACNHAN`): nếu gán thêm người, hồ sơ có thể tự giao cho người khác và các bước staff / manager sau đó sẽ khác.

### 0:00 - 0:45 Mở đầu

- Nói ngắn: kiến trúc backend Go + Next.js, luồng hồ sơ received → processing → approved / rejected → trả kết quả ([README](../README.md#kiến-trúc), [luồng xử lý](database-erd.md#4-dữ-liệu-cấu-hình)).
- Mở Swagger `/docs` một lần để cho thấy API có tài liệu.

### 0:45 - 2:15 Công dân: đăng ký, xem dịch vụ

- **Tài khoản:** công dân mới đăng ký (giữ nguyên cho các bước sau). Dự phòng: `001090012345` / `password123`.
- **UI:**
  1. `/register`: nhập CCCD 12 số chưa dùng, mật khẩu, họ tên, ngày sinh, giới tính, địa chỉ, SĐT (`09xxxxxxxx`), email; đăng ký xong tự đăng nhập.
  2. `/`: xem danh mục, gõ tìm "xac nhan" (không cần dấu), lọc theo nhóm.
  3. Mở dịch vụ "Xác nhận thông tin về cư trú" (`/services/:id`): mô tả, giấy tờ cần nộp, thời hạn, lệ phí, cơ quan tiếp nhận.
- **Swagger dự phòng:** `POST /api/auth/register`, `POST /api/auth/login`, `GET /api/service-categories`, `GET /api/services?q=CT-XACNHAN`, `GET /api/services/{id}`.

### 2:15 - 4:00 Công dân: nộp hồ sơ có tệp

- **Tài khoản:** công dân ở bước trên.
- **UI:** bấm "Nộp hồ sơ trực tuyến" → `/services/:id/apply`: nhập "Mục đích xác nhận", chọn tệp PDF cho "Tờ khai thay đổi thông tin cư trú (CT01)", bấm "Nộp hồ sơ". Ghi lại mã hồ sơ `HS-YYYYMMDD-NNNNNN` ở màn hình thành công. Mở Mailpit xem email xác nhận; mở `/notifications` thấy thông báo "đã được tiếp nhận".
- **Swagger dự phòng:** `GET /api/upload-limits`, `POST /api/applications` (multipart: `service_type_id`, `form_data` = `{"purpose":"...","ct01_form":"file_1"}`, `file_1`; header `Idempotency-Key` là UUID; gửi lại cùng key trả 201 kèm `Idempotent-Replayed: true`).

### 4:00 - 5:15 Staff: nhận hồ sơ, yêu cầu bổ sung

- **Tài khoản:** `staff.congan1@dvc.local` / `password123`, đăng nhập ở `/admin/login`.
- **UI:**
  1. Sidebar mục "Hồ sơ" có badge số hồ sơ mới; `/admin/applications` tab "Đang xử lý": hồ sơ vừa nộp in đậm kèm nhãn "Mới".
  2. Mở hồ sơ (`/admin/applications/:id`): người nộp, dữ liệu đã khai, tài liệu (tải xuống được), dòng thời gian. Badge trừ đi một vì đã mở xem.
  3. Bấm "Yêu cầu bổ sung", nhập ghi chú (vd. "Bổ sung bản sao CCCD"), bấm "Gửi yêu cầu": trạng thái thành "Yêu cầu bổ sung".
- **Swagger dự phòng (Bearer token cán bộ):** `GET /api/admin/applications/unseen-count`, `GET /api/admin/applications`, `GET /api/admin/applications/{id}`, `POST /api/admin/applications/{id}/request-supplement` (`{"note":"..."}`).

### 5:15 - 6:15 Công dân: theo dõi và nộp bổ sung

- **Tài khoản:** công dân ở bước 0:45.
- **UI:**
  1. Chuông ở header có số chưa đọc (khi gateway chạy, số này tăng ngay khi cán bộ xử lý hồ sơ mà không cần tải lại; tắt gateway thì chuông cập nhật bằng polling 60 giây); `/notifications` hiện thông báo "Hồ sơ HS-… cần bổ sung" (tiêu đề dạng `Hồ sơ <mã> cần bổ sung`) kèm ghi chú; bấm để đánh dấu đã đọc; Mailpit có email tương ứng. Công tắc "nhận email" bật tắt được tại đây.
  2. Bấm mã hồ sơ → `/applications/:code`: trạng thái "Yêu cầu bổ sung", dòng thời gian (không lộ tên cán bộ).
  3. Ở form bổ sung, chọn tệp, nhập ghi chú, bấm "Gửi bổ sung": hồ sơ về "Đang xử lý".
- **Swagger dự phòng (token công dân):** `GET /api/me/notifications`, `PATCH /api/me/notifications/{id}/read`, `GET /api/me/applications`, `GET /api/me/applications/{code}`, `POST /api/me/applications/{code}/supplements` (multipart: `note`, `file_1`).

### 6:15 - 7:00 Staff: chuyển hồ sơ cho trưởng phòng

- **Tài khoản:** `staff.congan1@dvc.local`.
- **UI:** mở lại hồ sơ, bấm "Chuyển hồ sơ", chọn người nhận "Phạm Quốc Huy (Trưởng phòng)", nhập tin nhắn nội bộ (công dân không thấy), xác nhận. Hồ sơ rời tab "Đang xử lý", sang tab "Đã xử lý" của staff (chỉ xem).
- **Swagger dự phòng:** `GET /api/admin/applications/forward-recipients`, `POST /api/admin/applications/{id}/forward` (`{"to_staff_account_id":<id>,"message":"..."}`).

### (tùy chọn, thêm 45 giây ngoài khung 15 phút) Chat nội bộ

- **Tài khoản:** `staff.congan1@dvc.local` và `manager.congan@dvc.local` (hai cửa sổ), thêm `staff.tuphap1@dvc.local` (phòng khác). Cần notification-service đang chạy để thấy realtime.
- **UI:**
  1. Staff mở hồ sơ vừa xử lý, ở panel "Trao đổi nội bộ" gõ một tin rồi Enter. Manager (đang ở trang bất kỳ) thấy badge "Tin nhắn" ở sidebar tăng trong < 1 giây; vào `/admin/messages` thấy tin, mở thread thì badge về 0.
  2. Staff Tư pháp mở trực tiếp `/admin/applications/:id` của hồ sơ đó: không có quyền xem hồ sơ nên không thấy panel chat (mở `/admin/messages?thread=<id>` của thread hồ sơ cũng chỉ ra "Bạn không còn quyền xem cuộc trò chuyện này.").
- **Swagger dự phòng:** `GET /api/admin/applications/{id}/chat-thread`, `POST /api/admin/chat/threads/{id}/messages` (`{"body":"..."}`), `GET /api/admin/chat/unread-count` (cán bộ phòng khác nhận 404).

### 7:00 - 8:30 Manager: duyệt, export hồ sơ

- **Tài khoản:** `manager.congan@dvc.local` / `password123`.
- **UI:**
  1. Sidebar có badge hồ sơ mới; mở hồ sơ. Nếu có tài liệu kết quả: bấm "Tải tài liệu phản hồi" TRƯỚC (sau khi duyệt nút này biến mất). Bấm "Duyệt", nhập ghi chú kết quả rồi bấm "Duyệt hồ sơ" trong hộp thoại: trạng thái "Đã duyệt"; công dân nhận thông báo và email.
  2. `/admin/applications` tab "Tất cả": bấm "Export CSV" để tải tệp CSV hồ sơ; mở bằng Excel (tiếng Việt hiển thị đúng).
- **Swagger dự phòng:** `POST /api/admin/applications/{id}/approve` (`{"note":"..."}`), `POST /api/admin/applications/{id}/forward`, `GET /api/admin/export/applications.csv?tab=all`.
- **Lưu ý:** staff không có quyền duyệt (nút "Duyệt" không hiện cho staff; gọi API trả 403). Có thể nhắc để minh họa phân quyền.

### 8:30 - 9:30 Hồ sơ tự trả kết quả, công dân thấy kết quả

- **Tài khoản:** `manager.congan@dvc.local` (người duyệt, vẫn đang mở hồ sơ), sau đó công dân.
- **UI:**
  1. Mở Mailpit `http://localhost:8025`: email kết quả đã tới. Trong vài giây hồ sơ tự "đã trả kết quả": nút "Trả kết quả" tự ẩn, dòng thời gian có "Tự động trả kết quả sau khi gửi email cho công dân" (không cần tải lại trang). Nút "Trả kết quả" chỉ là dự phòng khi email lỗi. Tab "Đã xử lý" của người duyệt hiển thị "Đã trả kết quả".
  2. Công dân vào `/applications/:code`: trạng thái "Đã duyệt", ghi chú kết quả, tài liệu phản hồi tải được, dòng thời gian đủ các bước.
- **Swagger dự phòng:** `POST /api/admin/applications/{id}/documents` (multipart, trước khi duyệt), `POST /api/admin/applications/{id}/approve`, `GET /api/admin/applications/{id}`, `POST /api/admin/applications/{id}/return-result` (dự phòng, 409 nếu đã tự trả), `GET /api/me/applications/{code}`, `GET /api/me/applications/{code}/documents/{docId}`.

### 9:30 - 13:30 Super admin: quản trị, nhật ký, import / export

- **Tài khoản:** super admin (`SUPER_ADMIN_EMAIL`).
- **UI:**
  1. **Người dùng** (`/admin/users/citizens`, `/admin/users/staff`): tìm công dân vừa đăng ký, mở chi tiết, khóa rồi mở khóa (phiên đang đăng nhập bị đăng xuất, mở khóa buộc đăng nhập lại); tab Cán bộ lọc theo vai trò / phòng ban.
  2. (Bỏ qua nếu thiếu giờ) **Phòng ban** (`/admin/departments`, `/admin/departments/:id`): xem Công an phường, trưởng phòng, danh sách cán bộ; mở hộp "Thêm cán bộ".
  3. (Bỏ qua nếu thiếu giờ) **Dịch vụ** (`/admin/service-types` → nhóm → dịch vụ): xem trình chỉnh trường thu thập của "Xác nhận thông tin về cư trú" và mục cán bộ phụ trách.
  4. **Nhật ký hoạt động** (`/admin/activity-logs`): lọc theo hành động `application.approve`, `application.forward`, `application.submit`, `auth.login`; thấy toàn bộ thao tác ở các bước trên (người thực hiện, mô tả, IP). Nút "Xóa log cũ" chỉ cho chọn ngày cách hôm nay từ 30 ngày trở lên và xóa vĩnh viễn log trước ngày đó: chỉ bấm trên DB demo, không bấm trên dữ liệu thật.
  5. **Import / Export** (`/admin/import-export`): tab Export bấm "Export công dân" (cột `submitted_count`); tab Import chọn "Phòng ban", "Tải file mẫu", thêm một dòng mã phòng mới rồi Import (200, đã nhập 1 dòng); import lại đúng file đó để thấy báo trùng. Import tài khoản (công dân / cán bộ) cần `DEFAULT_USER_PASSWORD` mạnh trong `backend/.env`, nếu không API trả 503.
- **Swagger dự phòng (token super admin):** `GET /api/admin/citizens`, `PATCH /api/admin/citizens/{id}/lock`, `PATCH /api/admin/citizens/{id}/unlock`, `GET /api/admin/staff-accounts`, `GET /api/admin/departments/{id}/staff`, `GET /api/admin/service-types/{id}`, `GET /api/admin/service-types/{id}/assignees`, `GET /api/admin/activity-logs`, `GET /api/admin/activity-logs/actions`, `DELETE /api/admin/activity-logs?before=YYYY-MM-DD`, `GET /api/admin/export/citizens.csv`, `GET /api/admin/import/{entity}/template`, `POST /api/admin/import/{entity}` (entity: `citizens`, `staff`, `departments`, `service-types`).

### 13:30 - 15:00 Chốt: chạy E2E

- **Lệnh:** `make e2e` (cần `hurl`; biến `E2E_BASE` mặc định `http://localhost:8080`, `E2E_PASSWORD` mặc định `password123`; API phải chạy với `SEED_DEMO=true`).
- **Nội dung:** `tests/hurl/demo_flow.hurl` chạy lại toàn bộ luồng bằng API qua 13 request: (1) đăng ký công dân mới, (2) đăng nhập, (3) tìm dịch vụ `CT-XACNHAN`, (4) nộp hồ sơ có tệp PDF và `Idempotency-Key` (tự giao cho `staff.congan1`), (5-6) đăng nhập `manager.congan` và `staff.congan1`, (7) staff mở hồ sơ, (8) staff chuyển cho trưởng phòng, (9) trưởng phòng duyệt, (10) chờ hồ sơ tự trả kết quả sau email (thử lại tối đa 10 giây, cần mailpit), (11) bấm trả kết quả tay bị 409, (12) công dân thấy hồ sơ đã duyệt, đã trả và có dòng tự động, (13) công dân có thông báo hồ sơ vừa duyệt. CCCD, email, SĐT sinh ngẫu nhiên nên chạy lại nhiều lần được.
- **Lưu ý khi giải thích:** thông báo cho công dân sinh ở bước duyệt (9), không phải khi trả kết quả; trả kết quả (tự động hay tay) và tải tài liệu phản hồi không tạo thông báo (D54 ở [database-erd.md](database-erd.md)).
- Kết luận ngắn: đối chiếu từng mục requirement ở [requirement-traceability.md](requirement-traceability.md), kèm các điểm ngoài phạm vi (eID; realtime có ở chuông thông báo và chat nội bộ, phần còn lại polling).

## Sau demo

- Hồ sơ, công dân và log tạo ra trong buổi demo nằm lại trong DB. Muốn lặp lại demo với dữ liệu sạch, dùng một database mới như mục [Chuẩn bị](#chuẩn-bị-trước-demo) (không xóa DB đang dùng).
- Mật khẩu `password123` của tài khoản demo chỉ dành cho dev; không bật `SEED_DEMO` ở môi trường thật.
