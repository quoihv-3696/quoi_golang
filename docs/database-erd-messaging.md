# Bảng hạ tầng messaging — outbox, chat nội bộ, DB notification-service

Tách từ [database-erd.md](database-erd.md) mục 3 (từ điển dữ liệu) để file chính không vượt giới hạn dòng; nội dung giữ nguyên. Các bảng này không có trong sơ đồ mục 2 của file chính (không FK hoặc thuộc DB khác). Index của `outbox_events`, `chat_*` nằm ở mục 5 file chính.

### outbox_events — transactional outbox (migration 000014)

Event ghi **cùng transaction** với thay đổi dữ liệu (rollback thì không có event); relay (`backend/internal/outbox`) đẩy sang exchange `psms.events` rồi đặt `published_at`. Không có FK (không vẽ trong sơ đồ). Định dạng message và payload: [docs/api.md](api.md#event-qua-rabbitmq).

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | uuid | | PK, default `gen_random_uuid()`; là `id` của envelope và `MessageId` của message, khóa chống trùng của consumer |
| aggregate | text | | đối tượng gốc (`notification`, `account`); để tra cứu khi điều tra, relay không đọc |
| aggregate_id | text | | id của đối tượng gốc (`notification`: id thông báo; `account`: `<citizen\|staff>:<id>`) |
| type | text | | routing key trên `psms.events` (vd. `notification.created`); tập mở theo phase nên không CHECK |
| version | int | | default 1; phiên bản schema của payload |
| payload | jsonb | | payload của event (xem `events/*.go`) |
| request_id | text | ✓ | `X-Request-ID` của request tạo event; NULL khi sinh ngoài request |
| created_at | timestamptz | | default now(); thành `occurred_at` của envelope |
| next_attempt_at | timestamptz | | default now(); relay chỉ lấy row tới hạn |
| published_at | timestamptz | ✓ | có giá trị = đã publish (broker xác nhận) |
| attempts | int | | default 0; số lần publish lỗi |
| last_error | text | ✓ | lý do lần lỗi gần nhất; event chỉ-push bị trả lại ghi `unroutable: push-only` (vẫn đã publish) |

Ghi chú:

- Giao **at-least-once**: crash giữa publish và COMMIT thì event gửi lại, consumer chống trùng theo `id`. **Không bảo đảm thứ tự** giữa các event (lô claim bằng `FOR UPDATE SKIP LOCKED`, nhiều relay chạy song song; row lỗi lùi hạn nên event sau có thể đi trước).
- Publish lỗi: `attempts + 1`, `next_attempt_at` lùi `min(2^attempts giây, 5 phút)` (attempts tính trước khi tăng: lỗi đầu 1s). **Không giới hạn số lần thử, chủ ý**: event của type bền (`events.DurableQueues`) chưa có queue nhận thì chờ tới khi queue được khai báo, không bỏ event. Báo động bằng `outbox_lag_seconds` ở `/api/health` và log WARN của relay khi event chờ quá 5 phút.
- Janitor (mỗi giờ) xóa row đã publish quá 7 ngày; payload có thông tin công dân nên không giữ lâu hơn. Từ issue #49 payload `notification.created` có thêm email người nhận + họ tên (khối `email`, khi gửi email qua queue), nên tới lúc janitor xóa (và trong message RabbitMQ) đây là dữ liệu cá nhân; mật khẩu tạm của email tài khoản mới thì không bao giờ vào outbox (D68).
- Relay đọc mỗi 500ms kể cả khi outbox rỗng (không lùi khi rảnh); chỉ lỗi publish mới lùi theo công thức trên.
- `notification.created` ghi cùng transaction nộp hồ sơ / quyết định hồ sơ. `account.sessions_revoked` thì ghi **sau** commit của thao tác tài khoản, best-effort (lỗi ghi chỉ log, như bước ghi Redis cùng chỗ), nên event này không bảo đảm có.

### chat_threads, chat_participants, chat_messages — chat nội bộ (migration 000015)

Chat giữa cán bộ: thread 1-1 (`direct`) và thread theo hồ sơ (`application`, mỗi hồ sơ một thread). API: [api.md](api.md#chat-nội-bộ).

**chat_threads**

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigserial | | PK |
| kind | text | | CHECK `chk_chat_threads_kind`: `direct` hoặc `application` |
| application_id | bigint | ✓ | FK → `applications` (RESTRICT); có khi và chỉ khi `kind = application` |
| direct_key | text | ✓ | `"<id nhỏ>:<id lớn>"` của hai cán bộ; có khi và chỉ khi `kind = direct` |
| created_at | timestamptz | | default now() |
| last_message_at | timestamptz | ✓ | NULL = chưa có tin: chưa hiện trong danh sách |

CHECK `chk_chat_threads_shape` ép khớp `kind` với cặp `application_id` / `direct_key`. Unique index partial `uq_chat_threads_application` (application_id) và `uq_chat_threads_direct` (direct_key): hai bên mở cùng lúc, hay mở lại, chỉ ra một thread.

**chat_participants** (PK `thread_id` + `staff_account_id`)

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| thread_id | bigint | | FK → `chat_threads` (CASCADE) |
| staff_account_id | bigint | | FK → `staff_accounts` (RESTRICT) |
| last_read_message_id | bigint | | default 0; tin người khác có id ≤ giá trị này coi là đã đọc; chỉ tăng, không vượt id tin mới nhất của thread |
| joined_at | timestamptz | | default now() |

**chat_messages**

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigserial | | PK |
| thread_id | bigint | | FK → `chat_threads` (CASCADE) |
| sender_id | bigint | | FK → `staff_accounts` (RESTRICT) |
| body | text | | CHECK `chk_chat_messages_body`: 1-2000 ký tự và ≤ 8000 byte (chữ nhiều byte / emoji không né được giới hạn dung lượng); service kiểm trước, CHECK là chốt cuối |
| created_at | timestamptz | | default now() |

- **Participant khác audience**: `chat_participants` chỉ giữ trạng thái đọc và danh sách nhận push, **không** cấp quyền. Quyền xem thread hồ sơ = phạm vi xem hồ sơ của cán bộ (`ApplicationAudience`, kiểm ở service mỗi request, không lưu ở DB), nên cán bộ mất quyền xem hồ sơ thì mất quyền vào thread dù còn dòng participant. Thread 1-1 chỉ cho hai người trong `direct_key`. Mở thread 1-1 chỉ thêm người mở; đối phương vào khi gửi tin đầu hoặc tự mở. Đánh dấu đã đọc tạo dòng participant nếu thiếu (đăng ký nhận push thread hồ sơ). Khi gửi tin, participants là: direct = cả hai; application = người gửi + người đang phụ trách + manager của phòng hồ sơ.
- **Lưu vĩnh viễn, có dữ liệu cá nhân**: tin nhắn không sửa / xóa / đính kèm và không có janitor; nội dung là thông tin trao đổi giữa cán bộ, có thể chứa dữ liệu công dân do cán bộ tự gõ. Bảng cần được bảo vệ và sao lưu như `applications`; cân nhắc chính sách lưu giữ khi triển khai thật. FK tới cán bộ / hồ sơ là `RESTRICT`; hồ sơ chỉ bị xóa mềm nên thread vẫn còn, truy cập bị chặn ở kiểm quyền (hồ sơ đã xóa → 404).
- **Ngoại lệ activity log**: chat không ghi `activity_logs` (D69): log là nhật ký thao tác, không nơi chép nội dung trao đổi; mỗi tin đã có người gửi + thời điểm trong `chat_messages`.
- Event `chat.message.created` (outbox, push-only) ghi cùng transaction với tin; payload không chứa nội dung ([api.md](api.md#event-qua-rabbitmq)).
### notification_service.processed_events — DB riêng của notification-service (migration 000001)

Đây là **database khác** `public_service` (tạo bởi `docker/init-databases.sql` / `make db-create`; test dùng `notification_service_test`), migration riêng ở `notification-service/migrations`, không có FK sang bảng nào của API và **không nằm trong sơ đồ ERD ở mục 2** (các bảng ở trên chỉ của `public_service`). Giao event at-least-once nên consumer claim `(event_id, consumer)` bằng `INSERT ... ON CONFLICT DO NOTHING` trong transaction trước khi làm việc; claim không được = event trùng, bỏ qua.

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| event_id | uuid | | PK (cùng `consumer`); `id` của envelope event |
| consumer | text | | PK (cùng `event_id`); tên consumer, cho phép nhiều consumer xử lý cùng một event |
| processed_at | timestamptz | | default now(); index `ix_processed_events_processed_at` để dọn bản ghi cũ |

### notification_service.email_deliveries — lịch sử gửi email (migration 000002)

Cùng DB `notification_service`. Một dòng cho mỗi email đã gửi (`sent`) hoặc bị park vào DLQ sau khi hết lượt thử (`dead`); email đang retry giữa chừng chưa có dòng. Không lưu thân email. Message hỏng / payload không hợp lệ vào DLQ không có dòng ở đây (chỉ log + header `x-park-reason`).

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigserial | | PK |
| event_id | uuid | | `id` của event `notification.created`; index `ix_email_deliveries_event` |
| event_type | text | | type của event gốc |
| template | text | | tên template email đã dựng |
| to_email | text | | email người nhận (dữ liệu cá nhân) |
| subject | text | | tiêu đề email |
| message_id | text | | `Message-ID` đã gửi, dạng `<event-id@domain>` (domain của `MAIL_FROM`), ổn định giữa các lần gửi lại |
| status | text | | CHECK `chk_email_deliveries_status`: `sent` hoặc `dead` |
| attempts | int | | số lần thử SMTP |
| last_error | text | ✓ | lỗi SMTP gần nhất; địa chỉ người nhận đã được che |
| created_at | timestamptz | | default now() |

`processed_events` dùng cho consumer `email` (claim trước khi gửi); janitor dọn bản ghi cũ hơn 30 ngày mỗi giờ (lâu hơn mọi khoảng retry, tối đa khoảng 36 phút). `email_deliveries` hiện không có janitor: bảng tăng theo số email, cân nhắc chính sách lưu giữ khi triển khai thật.

