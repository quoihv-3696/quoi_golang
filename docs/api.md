# API: quy ước và CSV

Tài liệu tham chiếu cho API của hệ thống: quy ước chung (lỗi, phân trang, xác thực, giới hạn, ghi log) và cách dùng export / import CSV với Excel. Danh sách endpoint đầy đủ nằm ở Swagger UI (`http://localhost:8080/docs`, spec: `/docs/swagger.json`); sau khi sửa annotation chạy `make swag`, rồi `make gen-api` để cập nhật type cho frontend. Thiết kế dữ liệu và các quyết định D…: [database-erd.md](database-erd.md). Hành vi từng trang giao diện: [frontend.md](frontend.md). Hướng dẫn chạy: [README](../README.md).

## Mục lục

- [Quy ước API](#quy-ước-api)
- [Rate limit route xác thực](#rate-limit-route-xác-thực)
- [Cache danh mục công khai](#cache-danh-mục-công-khai)
- [Event qua RabbitMQ](#event-qua-rabbitmq)
- [Realtime (WebSocket)](#realtime-websocket)
- [Chat nội bộ](#chat-nội-bộ)
- [Dùng CSV với Excel (export / import)](#dùng-csv-với-excel-export--import)

## Quy ước API

- Lỗi: `{"error":{"code","message","fields"?}}`
- Danh sách: `{"data":[...],"meta":{"page","size","total"}}`
- Xác thực: access token EdDSA (Ed25519; token HS256 cũ → 401) chỉ qua header `Authorization: Bearer`; cookie legacy `citizen_token` / `admin_token` không còn xác thực (đăng nhập / đăng xuất vẫn gửi Set-Cookie hết hạn để dọn trình duyệt còn sót, phase 10 gỡ). Đăng nhập (`POST /api/auth/login`, `POST /api/admin/auth/login`) và đổi mật khẩu trả `{access_token, token_type:"Bearer", expires_in, expires_at, citizen|staff}` (không còn trường `token`); hạn access token = `ACCESS_TOKEN_TTL` (mặc định 15m). Đồng thời API đặt refresh token trong cookie HttpOnly, SameSite=Strict: `citizen_refresh` (Path `/api/auth`) và `admin_refresh` (Path `/api/admin/auth`), cờ Secure theo `COOKIE_SECURE`; cán bộ có thêm cookie dấu hiệu `admin_signed_in` (Path `/`, SameSite=Lax, không phải bí mật) để frontend chặn sớm trang admin. Cờ Secure bật mặc định, máy local chạy http đặt `COOKIE_SECURE=false` (tên cũ `ADMIN_COOKIE_SECURE` vẫn được đọc khi chưa đặt biến mới). Tài khoản phải đổi mật khẩu thì mọi route khác trả 403 `password_change_required`; đăng nhập / đổi mật khẩu sai quá 5 lần trong 15 phút trả 429 `too_many_requests` kèm header `Retry-After` (giây).
  - Làm mới phiên: `POST /api/auth/refresh` (công dân) và `POST /api/admin/auth/refresh` (cán bộ). Chỉ đọc cookie refresh, không có body; bắt buộc header `X-Requested-With: psms`, và nếu request có `Origin` thì phải thuộc `APP_ALLOWED_ORIGINS`. 200 `{access_token, token_type, expires_in, expires_at}` kèm cookie refresh mới. Refresh token dùng một lần, mỗi lần refresh xoay sang token mới. Trình lại token vừa bị request khác xoay trong 10 giây (vd. hai tab cùng hết hạn access token, cùng gửi một cookie) → 409 `refresh_superseded`: phiên vẫn còn, cookie không bị xóa (lúc đó cookie đã là token mới của request thắng), client thử lại `/refresh`; frontend khóa refresh chéo tab (Web Locks) để ít gặp 409 và gặp 409 thì thử lại sau 200ms. Nếu response của lần xoay trước bị mất (cookie vẫn là token cũ) thì thử lại vẫn nhận 409 tới hết 10 giây, sau đó là reuse. 401 và xóa cookie phiên khi: thiếu / sai / hết hạn / đã thu hồi, chuỗi phiên quá `REFRESH_FAMILY_MAX_AGE` (720h) tính từ lúc đăng nhập, mật khẩu đã đổi, tài khoản đã xóa. Trình lại token đã xoay quá 10 giây (reuse) thu hồi cả chuỗi phiên và ghi log `auth.token_reuse`; token đã xoay được giữ tới khi chính nó hết hạn nên người dùng nghỉ nhiều ngày rồi quay lại vẫn bị nhận ra. 403 khi CSRF không đạt (thiếu header, `Origin` lạ) hoặc `account_locked`; 503 khi lỗi hạ tầng tạm thời (DB / Redis).
  - Đăng xuất (`POST /api/auth/logout`, `POST /api/admin/auth/logout`) luôn trả 204 kể cả khi token thiếu / sai (không còn 401; lỗi từng bước chỉ ghi log server), trừ khi thiếu header `X-Requested-With: psms` hoặc `Origin` ngoài `APP_ALLOWED_ORIGINS` (mặc định: origin của `APP_BASE_URL`) → 403. Thu hồi vẫn chạy hết dù client ngắt kết nối giữa chừng. Thu hồi chuỗi phiên của refresh token đang gửi, chặn access token (Bearer) nếu hợp lệ, rồi xóa cookie refresh, dấu hiệu `admin_signed_in` và cookie legacy.
  - Đổi / cấp lại mật khẩu, khóa, mở khóa, xóa tài khoản thu hồi mọi phiên của tài khoản (access token cũ bị từ chối, refresh token bị thu hồi). Sau khi super admin khóa, refresh trả 401 vì các dòng refresh đã bị thu hồi; đăng nhập lại mới báo `account_locked`. Mốc thu hồi `pwv` (micro giây) lưu Redis ở key `auth:revoked-acct:<typ>:<id>` với TTL = `ACCESS_TOKEN_TTL`, dành cho bên kiểm token không đọc DB (gateway); bản thân API kiểm `pwv` và trạng thái tài khoản trong DB ở mỗi request.
- Mã lỗi cần client xử lý riêng: 403 `account_locked` (tài khoản bị super admin khóa; cả hai site tự đăng xuất và báo lý do ở trang đăng nhập); 409 `stale_update` (khóa lạc quan ở mọi `PUT` có `updated_at`: `updated_at` đã cũ, tải lại bản mới rồi mới sửa, không bỏ chỉnh sửa như khi gặp lỗi khác) khác 409 `conflict` (vi phạm luật nghiệp vụ, vd. còn hồ sơ chưa trả kết quả, trùng dữ liệu). Client hủy request giữa chừng → 499 không body, log mức INFO (không phải sự cố server).
- Giới hạn đăng nhập sai đếm theo tên đăng nhập + IP client. Sau Next mọi request đến API từ IP của Next, nên khi deploy đặt `TRUSTED_PROXIES` (IP server Next) và cho proxy ngoài cùng (nginx / LB) ghi IP thật vào `X-Forwarded-For`; không thì ai biết email cán bộ cũng khóa được tài khoản đó 15 phút. Chặn flood theo IP có rate limit riêng, xem [mục Rate limit](#rate-limit-route-xác-thực).
- Giới hạn request (áp cho mọi request): body tối đa 1MB và phải gửi xong trong 30s, vượt thì 413 `payload_too_large` / 408 `request_timeout`; route nhận tệp gắn thêm `server.UploadLimits` để nâng lên 10 tệp × `MAX_UPLOAD_MB` + 1MB, tối đa 10 phút. Giới hạn kiểm khi handler đọc body (`Bind`...): route không dùng body thì bỏ qua phần body, không đọc vào bộ nhớ.

- Nhật ký hoạt động (chỉ super_admin):
  - `GET /api/admin/activity-logs`: mới nhất trước; lọc `page`, `size`, `action`, `actor_type`, `actor_id`, `entity_type`, `q`, `from`, `to`. `actor_id` phải kèm `actor_type` (ID công dân và cán bộ đánh số riêng nên có thể trùng; thiếu thì 422). `from` / `to` dạng `YYYY-MM-DD` theo giờ Việt Nam (UTC+7), `to` tính cả ngày đó.
  - `GET /api/admin/activity-logs/actions`: danh mục hành động `{"data":[{"code","label"}]}`.
  - `DELETE /api/admin/activity-logs?before=YYYY-MM-DD`: chỉ nhận ngày cách hôm nay từ 30 ngày trở lên; xóa log trước 00:00 (UTC+7) của ngày đó, trả `{"deleted": N}`. Lần xóa được ghi log ngay trong cùng transaction.
- Phòng ban và cán bộ (`/api/admin/departments`): đọc (`GET /`, `/:id`, `/:id/staff`) cho manager + super_admin, manager chỉ thấy phòng mình (phòng khác / đã xóa → 404); ghi chỉ super_admin: `POST /`, `PUT /:id`, `DELETE /:id`, `GET /:id/staff-candidates` (tối đa 20), `POST /:id/staff` (204), `DELETE /:id/staff/:staffAccountId` (204).
  - `PUT` thay toàn bộ và bắt buộc gửi lại `updated_at` đã đọc (thiếu → 422, khác bản đang lưu → 409 `stale_update`).
  - Xóa phòng là xóa mềm: 409 khi còn hồ sơ chưa trả kết quả của phòng, hoặc khi thành viên còn giữ hồ sơ chưa trả của phòng khác (được chuyển tới, D53); ngược lại gỡ mọi cán bộ, bỏ trưởng phòng, tắt dịch vụ của phòng (mã phòng và trưởng phòng dùng lại được).
  - Mỗi staff / manager thuộc tối đa 1 phòng; thêm người từ phòng khác = chuyển phòng, 409 nếu họ còn giữ hồ sơ chưa trả kết quả hoặc đang là trưởng phòng cũ. Trưởng phòng phải là manager (422), 409 nếu đang lãnh đạo phòng khác. Chi tiết: D24–D26 trong [docs/database-erd.md](database-erd.md).
- Tài khoản công dân và cán bộ (`/api/admin/citizens`, `/api/admin/staff-accounts`, chỉ super_admin): `GET /?page&size&q&status` (cán bộ thêm `role`, `department_id`), `POST /`, `GET /:id`, `PUT /:id`, `PATCH /:id/lock`, `PATCH /:id/unlock`, `PATCH /:id/password`, `DELETE /:id`. Tìm `q` dùng index trigram (extension `pg_trgm`, migration 000009; trusted như `unaccent`).
  - Tạo: super admin nhập mật khẩu ban đầu, tài khoản phải đổi mật khẩu ở lần đăng nhập đầu. `PUT` thay toàn bộ, bắt buộc gửi lại `updated_at` (thiếu → 422, đã cũ → 409 `stale_update`); CCCD của công dân và email của cán bộ không sửa được.
  - Email tài khoản mới: tạo xong (sau commit) backend xếp email HTML + text (`multipart/alternative`) gửi tới email của tài khoản, gồm tên đăng nhập (công dân: số CCCD; cán bộ: email), mật khẩu tạm và nút "Đăng nhập" (công dân `{APP_BASE_URL}/login`, cán bộ `{APP_BASE_URL}/admin/login`). Bỏ qua khi email tài khoản trống. Luôn do API gửi trực tiếp (không qua outbox / RabbitMQ để mật khẩu tạm không nằm trong `outbox_events` hay message), bất đồng bộ qua hàng đợi trong tiến trình (256 chỗ, 4 worker, timeout gửi 10s; đầy thì bỏ email và ghi WARN), cần `SMTP_ADDR` / `MAIL_FROM` của API ở cả hai chế độ `EMAIL_TRANSPORT`; gửi lỗi chỉ ghi log, response 201 không đổi (không có cờ "đã gửi"); dialog thông tin đăng nhập ở frontend hiện "Thông tin đăng nhập cũng được gửi tới {email}". Mật khẩu chỉ nằm trong thân email, không vào log / activity log / DB. Chỉ `POST` tạo của super admin gửi: tự đăng ký, import CSV, cấp lại mật khẩu không gửi email. Production cần SMTP có TLS / auth (hiện chỉ hỗ trợ SMTP không mã hóa kiểu Mailpit).
  - Khóa: tài khoản đang đăng nhập bị 403 `account_locked` ở request kế tiếp; mở khóa thu hồi mọi phiên cấp trước đó nên người dùng phải đăng nhập lại. Cấp lại mật khẩu (`PATCH /:id/password`) bắt đổi ở lần đăng nhập sau và thu hồi mọi phiên cũ (D22, D32). Khóa / mở khóa / mật khẩu / đăng nhập không đổi `updated_at`, form sửa đang mở vẫn lưu được (D36). Xóa là xóa mềm: 409 khi còn hồ sơ chưa trả kết quả (công dân: hồ sơ của họ; cán bộ: hồ sơ đang giữ).
  - Cán bộ: staff / manager bắt buộc có phòng ban, super_admin không thuộc phòng nào (422 `department_id`); đổi phòng, đổi trưởng phòng theo luật phase 07 (D25). Xóa cán bộ cùng transaction bỏ trưởng phòng, phân công dịch vụ và `department_id`. Không tự khóa / tự cấp lại mật khẩu / tự xóa / tự đổi vai trò (422; tự đổi mật khẩu qua `PUT /api/admin/me/password`); luôn còn ít nhất một super admin đang hoạt động (khóa, xóa, hạ vai trò người cuối → 409). Chi tiết: D31–D36 trong [docs/database-erd.md](database-erd.md).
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
  - Tắt email: nộp hồ sơ vẫn tạo thông báo `received` nhưng không gửi email (`emailed_at` NULL). Template 4 loại `received` / `supplement_required` (kèm ghi chú cán bộ) / `approved` (kèm ghi chú kết quả) / `rejected` (kèm lý do) nằm ở `backend/internal/services/notification_templates.go`, phase 16 chỉ việc gọi. Chi tiết: D43 (đã sửa ở D50) trong [docs/database-erd.md](database-erd.md).
  - Email thông báo hồ sơ là `multipart/alternative` (text + HTML có thanh đỏ, chữ "DV" và nút "Xem hồ sơ"); nút trỏ tới `{APP_BASE_URL}/applications/{mã hồ sơ}` (chưa đăng nhập thì frontend đẩy về `/login?next=…` rồi quay lại). `APP_BASE_URL` (mặc định `http://localhost:3000`) kiểm lúc khởi động: http/https, có host, không query / fragment; sai thì app dừng. Link chỉ lấy từ config, không từ header request. Template nằm ở `events/emailtemplate` (dùng chung API và notification-service).
- Hồ sơ của tôi (`/api/me/applications`, chỉ token công dân đã đổi mật khẩu; staff / không token → 401, `must_change_password` → 403 `password_change_required`, bị khóa → 403 `account_locked`):
  - `GET /api/me/applications?page&size&status`: mới nộp trước (`submitted_at DESC, id DESC`), mỗi dòng như hồ sơ gần đây ở `/api/me/profile`; `status` sai → 422.
  - `GET /api/me/applications/:code`: chỉ hồ sơ của mình; hồ sơ người khác / không có / mã sai dạng → 404. Trả dịch vụ (có cả khi đã xóa mềm), `form_fields` (bản chụp lúc nộp) + `form_data`, `documents`, `timeline` (cũ nhất trước, không có id / tên cán bộ, tin nhắn chuyển nội bộ bị ẩn), `result_note`, `rejection_reason`, `decided_at`, `returned_at`, `allowed_actions` (`["supplement"]` hoặc `[]`). Client tự hỏi lại định kỳ để theo dõi tiến trình.
  - `GET /api/me/applications/:code/documents/:docId`: tải tệp (`Content-Disposition: attachment` kèm `filename*` UTF-8, `X-Content-Type-Options: nosniff`, mime đã lưu); tài liệu không thuộc hồ sơ của mình → 404.
  - `POST /api/me/applications/:code/supplements`: `multipart/form-data` gồm `note` (tùy chọn, ≤ 2000 ký tự) và `file_1`..`file_10` (≥ 1 tệp, quy tắc tệp như nộp hồ sơ). Chỉ khi hồ sơ `supplement_required`, khác → 409; chủ hồ sơ và trạng thái được kiểm trước khi đọc body. Một transaction: khóa dòng hồ sơ `FOR UPDATE`, thêm tài liệu `supplement` (`field_key` NULL), chuyển `processing` (người giữ không đổi), ghi history `supplement`; lỗi thì xóa tệp đã lưu. Ghi log `application.supplement` (không kèm ghi chú). Trả chi tiết mới nhất.
  - Luật "ai được làm gì ở trạng thái nào" nằm ở package `backend/internal/workflow` (`Can`, `AllowedActions`; sai người → 404 với công dân / 403 với cán bộ, sai trạng thái → 409); phase 15 đã dùng, phase 16 phải dùng lại. Chi tiết: D44–D46 trong [docs/database-erd.md](database-erd.md).
- Quản lý hồ sơ phía cán bộ (`/api/admin/applications`, phase 15; staff / manager / super_admin đã đổi mật khẩu; công dân / không token → 401, `must_change_password` → 403 `password_change_required`, bị khóa → 403 `account_locked`). Phạm vi: super admin mọi hồ sơ; manager hồ sơ của phòng mình, hồ sơ đang ở cán bộ phòng mình, hồ sơ mình đang giữ / từng xử lý; staff hồ sơ mình đang giữ / từng xử lý; hồ sơ đã xóa mềm hoặc ngoài phạm vi → 404 (D47):
  - `GET /api/admin/applications?tab&page&size&status&service_type_id&citizen_q&assignee_id&from&to`: `tab=holding` (mình đang giữ, chưa trả kết quả, kèm `received_at`), `handled` (mình từng thao tác, nay không còn giữ hoặc đã trả kết quả, kèm `my_last_action` + người đang giữ), `all` (toàn bộ phạm vi, chỉ manager / super admin; staff → 422). Mặc định: super admin `all`, còn lại `holding`. `citizen_q` tìm họ tên (không dấu) / email / CCCD người nộp; `from` / `to` là ngày nộp theo giờ Việt Nam (`YYYY-MM-DD`, gồm cả ngày cuối); tham số sai → 422. Mỗi dòng có `is_new` (mình đang giữ mà chưa mở xem).
  - `GET /api/admin/applications/service-options` → `{data: [{id, name, deleted}]}`: mọi dịch vụ cho bộ lọc (kể cả đang tắt, đã xóa; chưa xóa trước rồi theo tên), mọi role cán bộ dùng được (`/api/admin/service-types` chỉ dành cho manager / super admin).
  - `GET /api/admin/applications/unseen-count` → `{count}`: số hồ sơ mình đang giữ, chưa mở xem, chưa trả kết quả (badge "Hồ sơ" ở sidebar).
  - `GET /api/admin/applications/status-counts?tab` → `{received, processing, supplement_required, approved, rejected}`: số hồ sơ của tab theo từng trạng thái bằng một câu `GROUP BY status` (thẻ số liệu trang tổng quan); phạm vi, tab mặc định và luật tab như danh sách (staff `tab=all` / tab sai → 422). Số của mỗi trạng thái bằng `meta.total` của danh sách cùng tab + `status`; trạng thái không có hồ sơ là 0.
  - `GET /api/admin/applications/:id`: người nộp (họ tên, CCCD, SĐT, email), người đang giữ, bản chụp form + `form_data`, tài liệu, dòng thời gian đầy đủ (người thao tác, người nhận, ghi chú kể cả tin nhắn chuyển nội bộ), `allowed_actions` từ `workflow.AllowedActions` (hồ sơ chỉ xem thì rỗng; sau khi duyệt / từ chối không còn `upload_response`), `is_new`.
  - `GET /api/admin/applications/:id/documents/:docId`: tải tệp như phía công dân (`attachment`, `nosniff`), theo phạm vi; tài liệu / tệp không có → 404.
  - `POST /api/admin/applications/:id/seen` → 204: chỉ người đang giữ ghi lần mở đầu tiên (`assignee_seen_at`); người khác / gọi lại vẫn 204 và không đổi gì; không ghi log, không đổi `updated_at` (D49).
  - `DELETE /api/admin/applications/:id`: chỉ super_admin (staff / manager → 403); 409 nếu hồ sơ chưa trả kết quả; xóa mềm, giữ tài liệu / lịch sử / thông báo, ghi log `application.delete`. Thông báo của hồ sơ đã xóa bị ẩn khỏi công dân (D50). Chi tiết: D47–D50 trong [docs/database-erd.md](database-erd.md).
- Xử lý hồ sơ phía cán bộ (`/api/admin/applications/:id/...`, phase 16; cùng điều kiện đăng nhập và phạm vi như phase 15; mỗi thao tác 200 trả lại chi tiết hồ sơ phía cán bộ). Luật ai làm gì ở trạng thái nào nằm ở `backend/internal/workflow`; thứ tự lỗi: JSON hỏng 400 (kiểm trước mọi lỗi khác) → 404 ngoài phạm vi → 403 sai người → 409 sai trạng thái / hồ sơ đã trả kết quả / vừa bị người khác đổi → 422 body (D51):
  - `GET /api/admin/applications/forward-recipients` → `{data: [{id, full_name, role, department: {id, name}}]}`: staff / manager đang hoạt động, đã thuộc phòng ban chưa xóa, trừ người gọi; theo tên phòng, manager trước, rồi họ tên; mọi role cán bộ dùng được.
  - `POST /:id/forward` `{to_staff_account_id, message?}`: người đang giữ, manager của phòng hồ sơ, manager của phòng người đang giữ, super admin; mọi trạng thái, hồ sơ chưa đóng. Người nhận phải là staff / manager đang hoạt động, có phòng ban, khác người gửi và người đang giữ (sai → 422 `to_staff_account_id`). `received` → `processing`, trạng thái khác giữ nguyên; người nhận thấy hồ sơ là "mới" (đặt lại `assignee_seen_at`). `message` (≤ 2000 ký tự) là tin nhắn nội bộ, công dân không thấy.
  - `POST /:id/request-supplement` `{note}` (bắt buộc): người đang giữ; `received` / `processing` → `supplement_required`.
  - `POST /:id/reject` `{reason}` (bắt buộc): người đang giữ hoặc super admin; `received` / `processing` / `supplement_required` → `rejected`; tự trả kết quả như approve (D65).
  - `POST /:id/approve` `{note?}`: manager đang giữ hoặc super admin (staff → 403); `received` / `processing` → `approved`, `note` thành `result_note`. Email kết quả gửi xong thì hồ sơ tự trả kết quả (`returned_at` + dòng timeline `return_result` có note tự động); công dân không nhận email thì trả ngay trong response (D65).
  - `POST /:id/return-result` `{note?}`: người đang giữ; `approved` / `rejected` chưa trả → ghi `returned_at`, đóng hồ sơ, không tạo thông báo. Chỉ là dự phòng khi hồ sơ chưa tự trả (D65); đã trả rồi → 409.
  - `POST /:id/documents` (`multipart/form-data`: `note?` + `file_1`..`file_10`, ≥ 1 tệp, quy tắc tệp như nộp hồ sơ, có `UploadLimits`): người đang giữ, chỉ trước khi quyết định (`received` / `processing` / `supplement_required`, D6); đã duyệt / từ chối → 409; thêm tài liệu `response`, công dân thấy và tải được ngay. Kiểm người / trạng thái trước khi đọc body.
  - `note` / `reason` / `message` tối đa 2000 ký tự, tính sau khi trim, theo code point Unicode (quá → 422). Hồ sơ đã trả kết quả chặn mọi thao tác (409). Tải tài liệu phản hồi phải làm trước khi duyệt / từ chối.
  - Yêu cầu bổ sung, từ chối, duyệt tạo thông báo + gửi email cho công dân (nếu bật) kèm ghi chú / lý do; trả kết quả và tải tài liệu không tạo thông báo. Activity log `application.forward` / `request_supplement` / `reject` / `approve` / `return_result` / `upload_response` (mô tả có mã hồ sơ, forward thêm tên người nhận, không kèm nội dung ghi chú). Mỗi thao tác một transaction: khóa dòng hồ sơ `FOR UPDATE` và kiểm lại luật (trượt → 409), forward khóa thêm người nhận `FOR SHARE`, dòng hồ sơ chỉ ghi một lần (D52); quá hạn transaction → 503. Activity log `application.return_result` của lần tự trả ghi sau commit, best-effort (history nằm trong transaction). Chi tiết: D51–D54, D65 trong [docs/database-erd.md](database-erd.md).
- Export / import CSV (phase 17 + 18, chỉ token cán bộ đã đổi mật khẩu; entity `citizens` / `staff` / `departments` / `service-types`):
  - Export tải về `text/csv` (UTF-8 BOM, `Cache-Control: no-store`, tên `<entity>-YYYYMMDD.csv` theo giờ VN): `GET /api/admin/export/applications.csv` (manager / super admin; chỉ hồ sơ trong phạm vi và nhận cùng bộ lọc `tab`, `status`, `service_type_id`, `citizen_q`, `from`, `to` như danh sách hồ sơ), `GET /api/admin/export/{citizens,staff,departments,service-types}.csv` (super admin). Lỗi quyền / bộ lọc trả JSON như thường; mỗi lần export ghi activity log `<entity>.export`.
  - Import (super admin): `GET /api/admin/import/:entity/template` tải file mẫu; `POST /api/admin/import/:entity` (`multipart/form-data`, trường `file`) → 200 `{imported}`. Entity lạ → 404.
  - Giới hạn: ≤ 5 MB, ≤ 5000 dòng dữ liệu, báo tối đa 100 lỗi. Tất cả hoặc không: có lỗi thì không ghi dòng nào. File sai nội dung → 422 `import_invalid` kèm `rows: [{row, column, message}]` (message "File có N lỗi, hiện M lỗi đầu" khi quá 100); trùng với dữ liệu có sẵn hoặc đụng nhau lúc ghi → 409; `DEFAULT_USER_PASSWORD` trống / yếu / còn là giá trị mẫu `change-me…` thì import công dân / cán bộ trả 503. File có ký tự NUL (vd. lưu dạng UTF-16) → 422 `fields.file`. Chi tiết: D55–D59 trong [docs/database-erd.md](database-erd.md).
- Nộp hồ sơ (`POST /api/applications`, chỉ token công dân đã đổi mật khẩu; staff token → 401): `multipart/form-data` gồm `service_type_id`, `form_data` (JSON object theo `key` trường), `service_version` (tùy chọn) và tệp `file_1`..`file_10`; dịch vụ tắt / đã xóa / không có → 404.
  - Trường file trong `form_data` trỏ tới tên ô tệp: `{"ct01_form":"file_1","residence_proof":["file_2","file_3"]}` (mảng khi trường `multiple`).
  - `service_version` = `updated_at` lấy từ `GET /api/services/:id` lúc tải form; khác bản đang lưu → 409 `stale_update` (bỏ trống thì không kiểm).
  - Kiểm theo trường đang bật; giá trị / tệp của trường đã tắt bị bỏ qua. Checkbox bắt buộc phải là `true`; text 255 / textarea 2000 ký tự nếu không có `max_length`; number trong `min..max`; date `YYYY-MM-DD`; select đúng một lựa chọn; email; SĐT được chuẩn hóa; checkbox không gửi lưu `false`; chữ có ký tự điều khiển / ký tự đảo hướng chữ (vd. U+202E) bị từ chối. Lỗi 422 theo `key` trường, `form_data`, `service_type_id`, `service_version`, `file_N` hoặc `files`.
  - `form_data` tối đa 1MB (quá → 413); nhiều key hơn số trường của form (và hơn 20) → một lỗi chung ở `form_data` thay vì lỗi theo từng key lạ.
  - Tệp pdf / jpg / png (sniff nội dung), ≤ `MAX_UPLOAD_MB` / tệp (quá → 413), ≤ 10 tệp; tên tệp được làm sạch.
  - 201 `{id, code, status, status_name, submitted_at}`; mã `HS-YYYYMMDD-NNNNNN` (ngày giờ Việt Nam, số từ sequence). Trong một transaction: tạo hồ sơ + tài liệu + lịch sử `submit` + thông báo `received`, tự giao cho cán bộ phụ trách dịch vụ đang xử lý ít hồ sơ chưa trả nhất (hòa → id nhỏ hơn), không có thì trưởng phòng, không có nữa thì chưa giao. Transaction có hạn 15s (chờ khóa quá lâu → 503, tệp đã lưu bị xóa). Sau commit gửi email xác nhận tới email tài khoản nếu bật `email_notifications` (lỗi chỉ log). Ghi log `application.submit` (không có CCCD / dữ liệu form). Chi tiết: D38–D42 trong [docs/database-erd.md](database-erd.md).
  - Header `Idempotency-Key` (tùy chọn, UUID; sai định dạng → 400): lưu trong DB, duy nhất theo công dân. Gửi lại cùng key → 201 trả hồ sơ đã tạo kèm `Idempotent-Replayed: true`; hồ sơ của key đó đã bị xóa mềm → 409. Kiểm trước khi đọc body (D60).
- Rate limit route xác thực: xem [mục riêng](#rate-limit-route-xác-thực).
- Giới hạn upload theo công dân (Redis, áp cho nộp hồ sơ và nộp bổ sung): 1 request chạy cùng lúc, 10 request / 10 phút; vượt → 429 kèm `Retry-After`, Redis lỗi → 503 (không bỏ qua giới hạn). Mọi request upload đều bị đếm, kể cả request bị 422 / 413 và request gửi lại cùng key (D61).
- `GET /api/upload-limits` (công khai): `{max_file_bytes, max_files, allowed_types}`; frontend dùng thay cho giá trị cứng.
- Tải tài liệu (công dân và cán bộ) trả `Cache-Control: private, no-store`.
- Vận hành (D62, D63, D68):
  - Email thông báo phụ thuộc `EMAIL_TRANSPORT`. `queue` (mặc định): API không gửi mà đặt `email{deliver,to,full_name,url}` vào event `notification.created`, notification-service gửi (retry + DLQ), thường dưới 2s sau thao tác; cần service đang chạy. `memory`: API tự gửi qua hàng đợi trong tiến trình 4 worker, sức chứa 256 (đầy thì bỏ email và ghi WARN, tắt server xả tối đa 15 giây). `emailed_at` giữ nghĩa cũ: ghi lần đầu email được SMTP nhận (chế độ `queue`: qua event `notification.emailed`).
  - Job dọn tệp mồ côi chạy 6 giờ một lần (advisory lock Postgres): chỉ xóa tệp đúng mẫu `yyyy/mm/<32hex>.<pdf|jpg|png>` và `.upload-*` cũ hơn 24 giờ mà không còn được tham chiếu, tối đa 1000 tệp mỗi lượt.
  - Chỉ xóa tệp đã lưu khi chắc chắn rollback trước COMMIT; COMMIT lỗi mà không rõ kết quả thì giữ tệp để job dọn sau.
- Frontend công dân: hết phiên giữa chừng thì hiện hộp thoại đăng nhập lại ngay tại chỗ, giữ nguyên form và tệp đã chọn.
- Danh mục công khai (không cần đăng nhập): `GET /api/service-categories` (chỉ nhóm có dịch vụ đang nhận, `{data:[{id, name, description}]}`), `GET /api/services?page&size&q&category_id` (dịch vụ đang nhận, xếp theo tên), `GET /api/services/:id` (chỉ trường đang bật, kèm `updated_at` để gửi lại làm `service_version` khi nộp hồ sơ; dịch vụ tắt / đã xóa → 404). Tìm `q` (cả ở admin) không phân biệt hoa thường và không cần dấu nhờ extension `unaccent` (migration 000008): user DB khi deploy cần quyền tạo extension (unaccent là trusted extension từ PostgreSQL 13).
- Body JSON sai UTF-8 → 400; ký tự NUL trong ô văn bản → 422 cho ô đó (cả `full_name`, `permanent_address`, `address`, `email` có NUL / UTF-8 sai: đăng ký, admin tạo / sửa công dân, sửa hồ sơ cá nhân dùng chung một validator; trước đây trả 500).
- Health: `GET /api/health` → 200 `{status, database, outbox_lag_seconds?}`; không kết nối được PostgreSQL → 503. `outbox_lag_seconds` là tuổi (giây) của event chờ đẩy sang RabbitMQ lâu nhất, 0 khi không còn event chờ; tăng dần nghĩa là relay không đẩy được (RabbitMQ tắt, lỗi lặp lại) nhưng `status` vẫn `ok`. Vắng mặt khi không đo được (lỗi chỉ ghi log, health không 503): hệ thống giám sát nên cảnh báo cả khi thiếu trường này, không chỉ khi giá trị lớn.
- `X-Request-ID`: giữ nguyên nếu client / proxy gửi chuỗi ≤ 128 ký tự chỉ gồm `[A-Za-z0-9._-]`; ngược lại API bỏ và dùng id tự sinh. Id này vào log, cột `outbox_events.request_id` và envelope event gửi sang service khác.
- Ghi log (cho dev): sau khi một thao tác thay đổi dữ liệu thành công, service gọi `ActivityLogService.Log(ctx, services.ActivityEntry{...})`. Ghi theo kiểu best-effort (lỗi ghi log không làm hỏng thao tác chính); người thực hiện và IP client lấy từ context của request. Mã hành động và nhãn tiếng Việt khai báo trong `backend/internal/models/activity_log_actions.go`.

## Rate limit route xác thực

GCRA trên Redis (`go-redis/redis_rate`), đếm chung giữa mọi instance API. Mỗi request đi qua một hoặc hai bucket; bị chặn thì không bị tính.

| Bucket | Route | Đếm theo | Giới hạn (`standard`) | Redis lỗi |
|---|---|---|---|---|
| `login_ip_citizen` / `login_ip_staff` | `POST /api/auth/login`, `POST /api/admin/auth/login` | IP client | 20 / phút, dồn tối đa 10 | 503 |
| `login_id_citizen` / `login_id_staff` | như trên (sau khi đọc body) | sha256 của số CCCD / email đã trim + chữ thường | 10 / phút, dồn tối đa 5 | 503 |
| `register_ip` | `POST /api/auth/register` | IP client | 10 / giờ, dồn tối đa 3 | 503 |
| `refresh_family_citizen` / `refresh_family_staff` | `POST /api/auth/refresh`, `POST /api/admin/auth/refresh` | `family_id` của refresh token (một lần đăng nhập, gồm mọi token xoay từ đó); chỉ tính lần xoay thật, kiểm trong transaction ngay trước khi xoay: token rác / thu hồi / reuse / hết hạn và 409 `refresh_superseded` không tính | 10 / phút, dồn tối đa 5 | cho qua + log WARN |
| `refresh_ip_citizen` / `refresh_ip_staff` | như trên | IP client | 300 / phút, dồn tối đa 100 | cho qua + log WARN |

- Login tính cả lần đúng. Bucket định danh chặn nhiều IP dồn vào một tài khoản; `LoginThrottle` (sai 5 lần / 15 phút theo tài khoản + IP → 429) vẫn giữ nguyên, chạy sau rate limit.
- Đánh đổi đã chấp nhận: ai biết số CCCD / email của người khác và gửi liên tục ≥ 10 lần / phút (một IP là đủ) thì chính chủ cũng nhận 429 khi đăng nhập trong lúc đó. GCRA tự hồi (mỗi 6 giây một lượt, không khóa cứng) nên hết bị dội là đăng nhập lại được ngay.
- Response của các route trên mang `X-RateLimit-Limit` (sức chứa bucket = số request dồn được), `X-RateLimit-Remaining` (số request còn gửi ngay được) và `X-RateLimit-Reset` (số giây tới khi bucket đầy lại). Qua nhiều bucket thì header là của bucket chặt nhất. Vượt → 429 `too_many_requests` kèm `Retry-After` (giây).
- Login / register fail-closed (Redis lỗi → 503 `service_unavailable`). Refresh fail-open: refresh token đã là credential (256 bit ngẫu nhiên), còn chặn nhầm thì frontend đăng xuất người dùng; bucket refresh chỉ để chặn vòng lặp dội DB. Token đổi sau mỗi lần refresh nên bucket đếm theo family: vòng lặp refresh thành công (frontend lỗi) bị 429 ở lần thứ 6 liên tiếp; 429 không xoay token, không xóa cookie. Bucket này kiểm sau các bước thu hồi phiên (reuse, tài khoản bị khóa / đổi mật khẩu) nên rate limit không che chúng; 409 không tính vì tự hết sau 10 giây (thành reuse), token rác chỉ bị bucket IP chặn. Mỗi lần kiểm có hạn 200ms.
- IP client: IPv6 đếm theo dải /64. `X-Forwarded-For` chỉ được đọc khi kết nối đến từ `TRUSTED_PROXIES` (xem README, mục "Rate limit và IP client").
- `RATE_LIMIT_PROFILE=relaxed` nhân mọi giới hạn ×100 cho dev / e2e; đặt `relaxed` cùng `COOKIE_SECURE=true` thì API ghi WARN lúc khởi động. Key trong Redis là `rate:rl:<bucket>:<subject>`, tự hết hạn; `make rl-reset` xóa hết. Key không chứa CCCD, email hay refresh token ở dạng gốc (bucket refresh dùng `family_id`, UUID ngẫu nhiên không dùng thay token được), nhưng sha256 không muối của số CCCD 12 chữ số dò ngược được bằng vét cạn, nên Redis phải được bảo vệ như DB (không mở ra ngoài).

## Cache danh mục công khai

Cache-aside trên Redis ở service cho 3 endpoint công khai; response mang `X-Cache: HIT` (từ cache) hoặc `MISS` (đọc DB).

| Endpoint | Cache khi | TTL |
|---|---|---|
| `GET /api/service-categories` | luôn | 5 phút |
| `GET /api/services` | không có `q`, `page` ≤ 10, `size` là 20 hoặc 100, trang có dữ liệu | 5 phút |
| `GET /api/services/:id` | dịch vụ đang nhận hồ sơ (404 không cache) | 60 giây |

- Lưu JSON của DTO công khai (không lưu trường nội bộ), nên lần trúng trả đúng từng byte như lần đọc DB. Tham số khác (tìm kiếm, trang sau, size khác, nhóm không tồn tại) luôn đọc DB để số key có trần: Redis chạy `noeviction` chung với blacklist đăng xuất, đầy thì đăng xuất lỗi 503. Giá trị > 256KB không cache (log WARN kèm key và kích thước).
- Invalidation theo version: key là `cache:catalog:v<n>:…`, version ở `cache:catalog:ver`. Sau khi commit, 8 thao tác admin (nhóm, dịch vụ: tạo / sửa / xóa; phòng ban: sửa / xóa) và mỗi lần API khởi động đều `INCR` version, nên lần đọc ngay sau đó lấy bản mới (`MISS`), rồi chạy nền (admin không phải chờ) xóa key của mọi version cũ (SCAN + UNLINK, hạn 1 giây) để rác không dồn trên Redis khi admin sửa liên tục; key sót lại (request đang đọc lúc dọn, lượt dọn hết hạn giữa chừng) được lượt invalidate sau xóa hoặc tự hết hạn. Đọc version trước khi đọc DB, nên request đọc DB cũ chỉ ghi vào key của version cũ. Chi tiết mang `updated_at` làm `service_version` khi nộp hồ sơ, nên không vì cache mà nộp bị 409 `stale_update`.
- Fail-open: Redis lỗi hoặc quá 100ms thì đọc DB (log WARN). Redis đầy (`noeviction` từ chối `INCR` / `SET` nhưng vẫn nhận `SCAN` / `UNLINK`) thì xóa mọi key `cache:catalog:v*` (cả version đang dùng, hạn 1 giây) trước khi thử `INCR` lại và xóa thêm nếu vẫn bị từ chối, nên lần đọc sau đọc DB thay vì nhận bản cũ (trừ key SCAN chưa kịp quét). Redis hỏng thì admin chờ tối đa khoảng 3 giây. Tăng version lỗi vì lý do khác (Redis treo, mất kết nối) thì thử lại 1 lần rồi log ERROR, bản cũ sống tới hết TTL (chi tiết tối đa 60 giây). Nhiều request cùng trượt một key chỉ đọc DB một lần (singleflight), kể cả khi Redis lỗi; request đang chờ rời đi khi client hủy, request đã bị hủy không mở lượt đọc DB, lượt đọc DB dùng chung có hạn 5 giây.
- Sửa danh mục thẳng trong DB (psql, không qua API admin) thì bản cũ còn tới hết TTL; khởi động lại API để làm mới ngay.

## Event qua RabbitMQ

API ghi event vào bảng `outbox_events` cùng transaction với thay đổi dữ liệu, relay nền đẩy sang RabbitMQ (cột, retry, janitor: [database-erd.md](database-erd-messaging.md#outbox_events--transactional-outbox-migration-000014); code hợp đồng: `events/`). RabbitMQ tắt thì API vẫn chạy, event chờ trong bảng.

- Exchange `psms.events`, kiểu `topic`, bền. Routing key = `type` của event.
- Message: `DeliveryMode` persistent, `MessageId` = `id` của event, `Type` = type, `Timestamp` = `occurred_at`, `ContentType` `application/json`; publish `mandatory` và chờ publisher confirm. Body là envelope:

| Trường | Ý nghĩa |
|---|---|
| `id` | uuid của event; giao at-least-once nên consumer chống trùng theo `id` |
| `type` | routing key |
| `version` | phiên bản schema của `payload` |
| `occurred_at` | thời điểm tạo event (UTC) |
| `request_id` | `X-Request-ID` của request tạo event; bỏ qua khi rỗng |
| `payload` | theo từng type |

- Không bảo đảm thứ tự giữa các event.
- Message bị broker trả lại (không queue nào nhận): type bền (`events.DurableQueues`) bị coi là lỗi và thử lại sau; type chỉ-push được đánh dấu đã publish với `last_error` = `unroutable: push-only`.

- Relay đọc outbox mỗi 500ms kể cả khi rỗng; queue bền được khai báo trước khi publish (khai báo lỗi thì dừng publish, `outbox_lag_seconds` tăng).

Queue bền (args nil trừ khi ghi chú; khai báo ở cả bên publish lẫn consume):

| Queue | Nhận | Ghi chú |
|---|---|---|
| `psms.email` | `notification.created`, `digest.created` | notification-service gửi email (digest tách nhánh theo type, không phát `notification.emailed`) |
| `psms.email.retry.1m` / `.5m` / `.30m` | không bind | `x-message-ttl` 1 / 5 / 30 phút, dead-letter qua exchange mặc định `""` về `psms.email`, không consumer |
| `psms.email.dlq` | không bind | email hết lượt thử hoặc message hỏng, header `x-park-reason`; xem / gửi lại: README mục "Email qua notification-service" |
| `psms.api.notification-emailed` | `notification.emailed` | API consume (cả hai chế độ) |

Payload v1 (`recipients[].kind` là `citizen` hoặc `staff`):

`notification.created`: công dân có thông báo mới (`note` bỏ khi rỗng). `email` bỏ khi không gửi qua service (chế độ `memory`, event cũ); `deliver` = chế độ `queue` + công dân bật nhận email + có địa chỉ; `url` là link "Xem hồ sơ" dựng từ `APP_BASE_URL`. Payload (và message RabbitMQ) chứa email người nhận và họ tên tới khi row outbox bị xóa (7 ngày).

```json
{"notification_id":12,"citizen_id":3,"type":"approved","title":"...","body":"...","note":"...",
 "application":{"id":7,"code":"HS-20261119-000007","service_name":"..."},
 "recipients":[{"kind":"citizen","id":3}]}
```

`notification.emailed` (v1): notification-service đã gửi xong email, ghi sau khi SMTP nhận và publish có confirm trước khi ack; có thể tới nhiều lần (message trùng phát lại), nên API xử lý idempotent: ghi `notifications.emailed_at` chỉ khi còn NULL (giữ mốc đầu) và tự trả kết quả hồ sơ approved / rejected (history `return_result` của người duyệt / từ chối, activity log). Message hỏng chỉ log và ack.

```json
{"notification_id":12,"source_event_id":"<uuid của notification.created>","message_id":"<event-id@domain>","sent_at":"2026-11-27T01:23:45Z"}
```

`account.sessions_revoked`: mọi phiên của tài khoản bị thu hồi; `account_type` là `citizen` hoặc `staff`, `cutoff_pwv` (micro giây Unix) trùng mốc ghi lên Redis. Ghi sau commit của thao tác tài khoản, best-effort.

```json
{"account_type":"staff","account_id":5,"cutoff_pwv":1763520000000000,"recipients":[{"kind":"staff","id":5}]}
```

`chat.message.created` (v1, push-only: không có queue bền, không bind email): một tin chat nội bộ vừa lưu, ghi cùng transaction với tin nhắn. `recipients` toàn `staff` = participants ∩ audience (quyền xem lúc gửi), gồm cả người gửi để tab khác của họ cập nhật; `application_id` chỉ có với thread hồ sơ. Không chứa nội dung tin.

```json
{"thread_id":7,"message_id":991,"sender_id":3,"kind":"application","application_id":9,"recipients":[{"kind":"staff","id":3},{"kind":"staff","id":5}]}
```

`digest.created` (v1): digest hồ sơ tồn đọng buổi sáng cho MỘT manager (cron trong API, mỗi ngày VN một lượt: README mục "Digest hồ sơ tồn đọng"; dấu mốc `digest_runs`: [database-erd.md](database-erd.md#digest_runs--dấu-mốc-digest-hồ-sơ-tồn-đọng-migration-000016)). Vừa bền trên `psms.email` (email tới `manager.email`, ghi `email_deliveries`, retry / DLQ như email thông báo) vừa push tới `recipients` (kind `staff`). `run_date` là ngày VN `YYYY-MM-DD`; `total` đếm đủ hồ sơ tồn đọng, `items` tối đa 50 dòng (cũ nhất trước); `assignee_name` bỏ khi chưa giao; `list_url` / `items[].url` dựng từ `APP_BASE_URL`; `days_stale` = số ngày tròn từ `last_activity_at`.

```json
{"run_date":"2026-11-30","stale_days":3,"total":2,
 "manager":{"id":4,"email":"...","full_name":"..."},"department_name":"...","list_url":"http://.../admin/applications",
 "items":[{"application_id":7,"code":"HS-20261119-000007","service_name":"...","status":"processing","status_name":"...",
           "assignee_name":"...","last_activity_at":"2026-11-25T03:00:00Z","days_stale":5,"url":"http://.../admin/applications/7"}],
 "recipients":[{"kind":"staff","id":4}]}
```

## Realtime (WebSocket)

Gateway nằm trong notification-service: `GET ws://<service>:8081/ws` (cổng `PORT`). Trình duyệt nối thẳng tới đây, Next không chuyển tiếp WebSocket. Chỉ đẩy gợi ý (id), không đẩy nội dung: client nhận gợi ý rồi tải lại qua REST, nơi quyền truy cập được kiểm. Cấu hình: [README](../README.md#biến-môi-trường); phía client: [frontend.md](frontend.md#realtime-websocket).

Trước khi nâng cấp (HTTP thường):

- `Origin` phải khớp đầy đủ `scheme://host[:port]` với một phần tử của `WS_ALLOWED_ORIGINS`; sai hoặc thiếu header → 403.
- Upgrade tối đa 60 lần / phút / IP (burst 20) → 429. Redis lỗi thì cho qua (ghi WARN).

Sau khi nâng cấp:

1. Trong 5 giây client gửi đúng một message `{"type":"auth","token":"<access token>"}` (token không nằm trong URL). Thiếu, sai định dạng hoặc quá hạn → đóng 1008.
2. Server trả `{"type":"auth_ok","expires_at":"2026-11-12T08:15:00Z"}` (hạn của access token).
3. Từ đó chỉ server gửi; client gửi bất cứ gì → đóng 1008. Message > 4KB → đóng 1009.

Message từ server:

| `type` | Dữ liệu | Ý nghĩa |
|---|---|---|
| `auth_ok` | `expires_at` | Xác thực xong |
| `notification.created` | `data: {notification_id, application_id}` | Công dân có thông báo mới (chỉ gửi cho công dân nhận, chỉ id: tải lại thông báo qua REST) |
| `chat.message.created` | `data: {thread_id, message_id}` | Tin chat mới (chỉ gửi cho cán bộ nhận, chỉ id: tải tin / danh sách qua REST, nơi quyền được kiểm lại) |
| `digest.created` | `data: {total, stale_days}` | Digest hồ sơ tồn đọng (chỉ gửi cho manager nhận, kind `staff`; danh sách hồ sơ lấy qua REST) |
| `resync` | không | Gateway vừa nối lại RabbitMQ, có thể đã lỡ message: client invalidate dữ liệu đang hiển thị |

Mã đóng:

| Mã | Khi nào | Client nên |
|---|---|---|
| 1008 | auth thiếu / sai / token bị thu hồi, message sau auth | refresh token; signed-out thì kết thúc phiên |
| 4001 | access token hết hạn (không re-auth trong kết nối) | lấy token mới rồi nối lại |
| 4003 | `account.sessions_revoked`: chỉ đóng socket có `pwv` < `cutoff_pwv` của event (tab đã có token mới hơn không bị đóng) | refresh; thường là signed-out |
| 1011 | lỗi nội bộ, gồm Redis lỗi lúc kiểm token | nối lại có backoff |
| 1013 | vượt giới hạn: 1000 socket chưa auth / instance, 20 / IP, 10 / tài khoản, hoặc client đọc quá chậm | nối lại có backoff |
| 1001 | gateway tắt | nối lại có backoff |
| 1009 | message quá 4KB | |

Server ping mỗi 30 giây, không có pong trong 10 giây thì ngắt (socket mất mạng được gỡ trong khoảng 40 giây).

Kiểm token (`authcontract.Verifier` trong `events/authcontract`, cùng code với test hợp đồng ở backend): chữ ký EdDSA bằng khóa công khai `JWT_PUBLIC_KEY` (gateway không ký được token), có `exp`, `typ` là `citizen` hoặc `staff`; từ chối nếu jti nằm trong blacklist `auth:revoked:<jti>` hoặc `pwv` nhỏ hơn mốc thu hồi ở `auth:revoked-acct:<typ>:<id>` (cả hai do API ghi, xem [Quy ước API](#quy-ước-api)). Redis lỗi thì không kết luận được → 1011.

Đường giao message: mỗi instance gateway tạo một queue push riêng (exclusive, auto-delete, `x-message-ttl` 10s, `x-max-length` 1000) bind exchange `psms.events` với `notification.created`, `chat.message.created`, `digest.created` và `account.sessions_revoked`. Message có thể mất theo thiết kế (queue đầy / quá 10s / broker rớt): chúng chỉ là gợi ý, client tải lại sau khi (nối lại) hoặc nhận `resync`; chuông vẫn polling 60 giây làm dự phòng. Chạy nhiều instance thì mỗi instance giữ socket riêng và nhận đủ event.

Giới hạn đã biết:

- IP lấy từ `RemoteAddr`. Sau proxy / LB mọi client dùng chung IP của proxy (giới hạn theo IP gộp chung); IPv6 chưa gom theo /64. Cấu hình trusted proxy chưa làm.
- Đăng xuất một token không đóng socket đang mở của token đó (socket sống tới khi token hết hạn, tối đa `ACCESS_TOKEN_TTL`); chỉ thu hồi cấp tài khoản (đổi / cấp lại mật khẩu, khóa, xóa) mới đóng socket. Tab vừa đăng xuất tự dừng client của nó.
- `GET /health` của service có thêm `ws_connections` (số socket đã xác thực của instance).

## Chat nội bộ

Chat giữa cán bộ (mọi role), tiền tố `/api/admin`. Hai loại thread: `direct` (1-1) và `application` (mỗi hồ sơ một thread). Chỉ nhắn chữ: tin lưu vĩnh viễn, không sửa / xóa / đính kèm. Chi tiết bảng: [database-erd.md](database-erd-messaging.md#chat_threads-chat_participants-chat_messages--chat-nội-bộ-migration-000015). Giao diện: trang `/admin/messages` và panel "Trao đổi nội bộ" trong chi tiết hồ sơ (xem [frontend.md](frontend.md#chat-nội-bộ)).

| Endpoint | Mô tả | Mã trả về |
|---|---|---|
| `GET /chat/threads` | Thread của tôi, mới nhất trước; `page`, `size` (mặc định 20, tối đa 100). Chỉ thread đã có tin; mỗi dòng có `last_message`, `unread_count`, `peer` (direct) hoặc `application_id` / `application_code` | 200; 422 phân trang sai |
| `POST /chat/threads/direct` | Body `{staff_account_id}`: lấy hoặc tạo thread 1-1 | 201 mới tạo, 200 đã có; 400 body JSON sai; 404 cán bộ không có / khóa / xóa; 422 thiếu id hoặc trùng chính mình |
| `POST /applications/:id/chat-thread` | Lấy hoặc tạo thread của hồ sơ (có ghi DB nên là POST, không body; GET không còn tồn tại) | 201 mới tạo, 200 đã có; 404 |
| `GET /chat/threads/:id/messages` | `{data, has_more}`, tin mới nhất trước; `before_id` (keyset: lấy tin có id nhỏ hơn), `limit` 1..100 mặc định 50 | 200; 404; 422 tham số sai |
| `POST /chat/threads/:id/messages` | Body `{body}`; trả tin vừa lưu | 201; 400 body JSON sai; 404; 422 nội dung sai; 429 gửi quá nhanh; 503 kho đếm rate limit lỗi |
| `PUT /chat/threads/:id/read` | Body `{last_read_message_id}` (≥ 1) | 204; 400 body JSON sai; 404; 422 |
| `GET /chat/unread-count` | `{total}` tin chưa đọc của người khác | 200 |
| `GET /chat/contacts` | Danh bạ: cán bộ đang hoạt động trừ mình, tối đa 20, tìm `q` theo họ tên / email; có `email`, `role`, `department_name` | 200; 422 `q` sai; 429; 503 |

Mọi endpoint còn trả 401 / 403 theo quy ước chung. Mở thread 1-1 chỉ thêm người mở vào thread; đối phương vào khi gửi tin đầu tiên hoặc tự mở thread.

- **404 thay cho 403**: không có quyền, thread không tồn tại, hồ sơ đã xóa mềm hay ngoài phạm vi xem đều trả 404, không lộ sự tồn tại. Quyền xem thread hồ sơ = phạm vi xem hồ sơ của cán bộ (`ApplicationAudience` trong `repository/application_audience.go` phản chiếu `ApplicationScope`, có test đối chiếu); mất quyền xem hồ sơ thì mất quyền đọc / gửi / đánh dấu đọc thread đó ngay.
- **Nội dung tin** (sai → 422): cắt khoảng trắng hai đầu (gồm NBSP), 1-2000 ký tự (rune) và tối đa 8000 byte; ký tự điều khiển bị từ chối trừ `\n` và `\t` (gồm `\r`, nên xuống dòng kiểu Windows phải đổi thành `\n`); ký tự định hướng văn bản hai chiều (bidi: U+202A–202E, U+2066–2069, U+200E, U+200F, U+061C) và ký tự ngắt dòng / đoạn Unicode U+2028, U+2029 bị từ chối (ZWJ U+200D của emoji ghép vẫn hợp lệ). Cột `body` có CHECK tương ứng làm chốt cuối.
- **Đánh dấu đã đọc**: mốc chỉ tăng (mốc nhỏ hơn mốc hiện tại bị bỏ qua), bị kẹp ở id tin mới nhất của thread, và tạo dòng participant nếu chưa có: đánh dấu đã đọc một thread hồ sơ cũng là đăng ký nhận push của thread đó.
- **Người tham gia khi gửi tin**: thread 1-1 là cả hai người; thread hồ sơ là người gửi + người đang phụ trách hồ sơ + các manager của phòng ban hồ sơ. Người nhận push = participants ∩ audience (còn quyền xem lúc gửi), gồm cả người gửi.
- **Rate limit** theo id cán bộ (không theo IP): `chat_send` 30 lần / phút, `chat_contacts` 60 lần / phút; vượt → 429 kèm `Retry-After`. Fail-closed: kho đếm (Redis) lỗi → 503 `service_unavailable`. `RATE_LIMIT_PROFILE=relaxed` nhân ×100.
- **Realtime**: sau commit, event `chat.message.created` (xem [Event qua RabbitMQ](#event-qua-rabbitmq)) tới gateway, gateway đẩy `{type:"chat.message.created", data:{thread_id, message_id}}` cho socket của cán bộ nhận ([Realtime](#realtime-websocket)). Chỉ là gợi ý: client tải tin qua REST; lỡ message thì tải lại khi nối lại hoặc nhận `resync`.
- **Không ghi activity log** cho chat (ngoại lệ cố ý: nhật ký không phải nơi lưu nội dung trao đổi riêng, tránh nhân bản dữ liệu và ngập log); tin nhắn là dữ liệu cá nhân, xem ghi chú ở ERD.

## Dùng CSV với Excel (export / import)

- Lưu file bằng "CSV UTF-8"; file dùng `;` làm dấu phân cách cũng được nhận. Cột lạ bị bỏ qua, cột thiếu là lỗi file.
- Export bọc CCCD / SĐT / mã / ngày sinh dạng `="…"` để Excel giữ số 0 đầu và không đổi ngày sinh sang định dạng ngày của máy (import chỉ nhận `YYYY-MM-DD`); tự gõ file thì định dạng các cột này là Text. Ô `="…"` phải nằm trong cặp nháy CSV như Excel lưu, và chỉ được gỡ khi bên trong là chữ số / dấu `-`.
- Thứ tự import: phòng ban → cán bộ (bắt buộc `department_code`); lĩnh vực phải có sẵn trước khi import dịch vụ.
- Tài khoản import dùng mật khẩu `DEFAULT_USER_PASSWORD` (`backend/.env`; trống, yếu hoặc còn là giá trị mẫu `change-me…` thì import tài khoản bị 503 — đặt mật khẩu riêng vì công dân đăng nhập bằng CCCD) và phải đổi mật khẩu ở lần đăng nhập đầu. Dịch vụ import ở trạng thái tắt.
- File export cán bộ có dòng super_admin và cán bộ chưa có phòng ban: muốn import lại thì bỏ các dòng đó.
