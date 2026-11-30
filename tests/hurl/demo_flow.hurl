# Luồng E2E của hệ thống dịch vụ công: công dân nộp hồ sơ, cán bộ xử lý, công dân nhận kết quả.
#
# Chạy bằng `make e2e` (tự sinh cccd / email / phone ngẫu nhiên nên chạy lại bao nhiêu lần cũng được). Cần API chạy với
# SEED_DEMO=true và biến: base, cccd, email, phone, password (xem Makefile). cccd và phone phải bọc nháy kép như dưới
# đây, nếu không Hurl hiểu là số và bỏ số 0 đầu. Chạy tay:
#   hurl --test --variable base=http://localhost:8080 --variable 'cccd="001234567890"' \
#        --variable email=e2e@example.com --variable 'phone="0912345678"' --variable password=password123 \
#        tests/hurl/demo_flow.hurl
#
# Dịch vụ dùng: CT-XACNHAN "Xác nhận thông tin về cư trú" (phòng CAP, Công an phường). Dịch vụ này chỉ có một cán bộ
# phụ trách là staff.congan1 nên hồ sơ luôn được giao cho người đó; trưởng phòng CAP là manager.congan. Mật khẩu chung
# của tài khoản demo là password123.
#
# Luồng: đăng ký -> đăng nhập -> nộp hồ sơ (PDF + Idempotency-Key) -> staff chuyển cho trưởng phòng -> trưởng phòng duyệt
# -> email kết quả gửi xong thì hồ sơ tự trả kết quả (bước 10 chờ tối đa 10 giây; cần mailpit / SMTP_ADDR của API) ->
# nút "Trả kết quả" tay bị 409 -> công dân thấy approved, đã trả và có thông báo -> refresh token xoay ra access token
# mới -> đăng xuất thì refresh bị 401 -> chat nội bộ: staff mở thread hồ sơ và gửi tin, trưởng phòng thấy 1 tin chưa đọc,
# đánh dấu đã đọc thì về 0. Access token chỉ đi qua header Authorization: Bearer; refresh / logout đọc cookie
# (citizen_refresh / admin_refresh) nên bắt buộc thêm header X-Requested-With: psms.
#
# Chạy lặp: API nên đặt RATE_LIMIT_PROFILE=relaxed (không kiểm 429 ở đây) và notification-service phải chạy (bước 10 chờ
# notification.emailed). Mỗi lần chạy có công dân và hồ sơ mới nên thread chat cũng mới; unread-count của trưởng phòng
# về 0 ở cuối mỗi lượt, nhưng DB dùng chung có tin chưa đọc khác của manager.congan thì bước 17 lệch: dùng stack cách ly.

# --- 1. Công dân đăng ký tài khoản mới (không cần mật khẩu đổi lần đầu) ---
POST {{base}}/api/auth/register
Content-Type: application/json
{
  "citizen_id_number": "{{cccd}}",
  "password": "{{password}}",
  "full_name": "Công dân E2E",
  "date_of_birth": "1990-05-20",
  "gender": "male",
  "permanent_address": "12 Lý Thường Kiệt, Hoàn Kiếm, Hà Nội",
  "phone": "{{phone}}",
  "email": "{{email}}"
}
HTTP 201
[Asserts]
jsonpath "$.citizen_id_number" == "{{cccd}}"
jsonpath "$.status" == "active"

# --- 2. Công dân đăng nhập bằng CCCD, lấy access token (Bearer); refresh token nằm trong cookie citizen_refresh ---
POST {{base}}/api/auth/login
Content-Type: application/json
{
  "citizen_id_number": "{{cccd}}",
  "password": "{{password}}"
}
HTTP 200
[Captures]
citizen_access: jsonpath "$.access_token"
[Asserts]
jsonpath "$.access_token" isString
jsonpath "$.token_type" == "Bearer"
jsonpath "$.token" not exists
jsonpath "$.citizen.must_change_password" == false

# --- 3. Tìm id dịch vụ CT-XACNHAN trong danh mục công khai ---
GET {{base}}/api/services?q=CT-XACNHAN
HTTP 200
[Captures]
service_id: jsonpath "$.data[0].id"
[Asserts]
jsonpath "$.data[0].code" == "CT-XACNHAN"

# --- 4. Công dân nộp hồ sơ: multipart có form_data khớp schema (purpose + ct01_form) và tệp PDF mẫu ---
# Idempotency-Key là UUID mới mỗi lần; hồ sơ được tự giao cho staff.congan1 (cán bộ phụ trách duy nhất).
POST {{base}}/api/applications
Authorization: Bearer {{citizen_access}}
Idempotency-Key: {{newUuid}}
[MultipartFormData]
service_type_id: {{service_id}}
form_data: {"purpose":"Xin xác nhận cư trú để làm thủ tục vay vốn","ct01_form":"file_1"}
file_1: file,fixtures/sample.pdf; application/pdf
HTTP 201
[Captures]
app_id: jsonpath "$.id"
app_code: jsonpath "$.code"
[Asserts]
jsonpath "$.code" startsWith "HS-"
jsonpath "$.status" == "received"

# --- 5. Cán bộ trưởng phòng đăng nhập trước để lấy id (người nhận khi chuyển hồ sơ) ---
POST {{base}}/api/admin/auth/login
Content-Type: application/json
{
  "email": "manager.congan@dvc.local",
  "password": "{{password}}"
}
HTTP 200
[Captures]
manager_access: jsonpath "$.access_token"
manager_id: jsonpath "$.staff.id"
[Asserts]
jsonpath "$.staff.role" == "manager"

# --- 6. Cán bộ được giao (staff.congan1) đăng nhập ---
POST {{base}}/api/admin/auth/login
Content-Type: application/json
{
  "email": "staff.congan1@dvc.local",
  "password": "{{password}}"
}
HTTP 200
[Captures]
staff_access: jsonpath "$.access_token"
staff_id: jsonpath "$.staff.id"
[Asserts]
jsonpath "$.staff.role" == "staff"

# --- 7. Staff mở hồ sơ: đang được giao cho mình và là hồ sơ mới ---
GET {{base}}/api/admin/applications/{{app_id}}
Authorization: Bearer {{staff_access}}
HTTP 200
[Asserts]
jsonpath "$.code" == "{{app_code}}"
jsonpath "$.assignee.id" == {{staff_id}}
jsonpath "$.allowed_actions" contains "forward"

# --- 8. Staff chuyển hồ sơ cho trưởng phòng ---
POST {{base}}/api/admin/applications/{{app_id}}/forward
Authorization: Bearer {{staff_access}}
Content-Type: application/json
{
  "to_staff_account_id": {{manager_id}},
  "message": "Hồ sơ đủ giấy tờ, trình trưởng phòng duyệt"
}
HTTP 200
[Asserts]
jsonpath "$.assignee.id" == {{manager_id}}

# --- 9. Trưởng phòng duyệt hồ sơ (công dân nhận thông báo "approved" và email kết quả) ---
POST {{base}}/api/admin/applications/{{app_id}}/approve
Authorization: Bearer {{manager_access}}
Content-Type: application/json
{
  "note": "Đã xác nhận, nhận kết quả tại quầy một cửa"
}
HTTP 200
[Asserts]
jsonpath "$.status" == "approved"
jsonpath "$.decided_at" isString

# --- 10. Email kết quả gửi xong (nền) thì hồ sơ tự trả kết quả: chờ returned_at, không còn thao tác, có dòng tự động ---
GET {{base}}/api/admin/applications/{{app_id}}
Authorization: Bearer {{manager_access}}
[Options]
retry: 20
retry-interval: 500
HTTP 200
[Asserts]
jsonpath "$.status" == "approved"
jsonpath "$.returned_at" isString
jsonpath "$.allowed_actions" count == 0
jsonpath "$.timeline[?(@.action=='return_result')].note" == "Tự động trả kết quả sau khi gửi email cho công dân"

# --- 11. Nút tay chỉ là dự phòng: hồ sơ đã tự trả thì trả lần hai bị 409 ---
POST {{base}}/api/admin/applications/{{app_id}}/return-result
Authorization: Bearer {{manager_access}}
Content-Type: application/json
{}
HTTP 409

# --- 12. Công dân xem chi tiết: approved, đã trả kết quả, có ghi chú kết quả và dòng tự động ---
GET {{base}}/api/me/applications/{{app_code}}
Authorization: Bearer {{citizen_access}}
HTTP 200
[Asserts]
jsonpath "$.status" == "approved"
jsonpath "$.result_note" contains "quầy một cửa"
jsonpath "$.returned_at" isString
jsonpath "$.allowed_actions" count == 0
jsonpath "$.timeline[?(@.action=='return_result')].note" == "Tự động trả kết quả sau khi gửi email cho công dân"

# --- 13. Công dân có thông báo hồ sơ vừa duyệt trong /me/notifications ---
GET {{base}}/api/me/notifications?unread_only=true
Authorization: Bearer {{citizen_access}}
HTTP 200
[Asserts]
jsonpath "$.unread_count" >= 2
jsonpath "$.data[?(@.application_code=='{{app_code}}' && @.type=='approved')].id" exists
jsonpath "$.data[?(@.application_code=='{{app_code}}' && @.type=='received')].id" exists

# --- 14. Công dân refresh: cookie citizen_refresh (Hurl giữ cookie jar) xoay ra access token mới dùng được ---
POST {{base}}/api/auth/refresh
X-Requested-With: psms
HTTP 200
[Captures]
citizen_access: jsonpath "$.access_token"
[Asserts]
jsonpath "$.access_token" isString
jsonpath "$.token_type" == "Bearer"

GET {{base}}/api/me
Authorization: Bearer {{citizen_access}}
HTTP 200

# --- 15. Công dân đăng xuất (204), rồi refresh bằng cookie vừa bị xóa / thu hồi thì 401 ---
POST {{base}}/api/auth/logout
Authorization: Bearer {{citizen_access}}
X-Requested-With: psms
HTTP 204

POST {{base}}/api/auth/refresh
X-Requested-With: psms
HTTP 401

GET {{base}}/api/me
Authorization: Bearer {{citizen_access}}
HTTP 401

# --- 16. Chat: staff.congan1 mở thread của hồ sơ (lần đầu 201, đã có thread thì 200) và gửi một tin ---
POST {{base}}/api/admin/applications/{{app_id}}/chat-thread
Authorization: Bearer {{staff_access}}
HTTP 201
[Captures]
thread_id: jsonpath "$.id"
[Asserts]
jsonpath "$.kind" == "application"
jsonpath "$.application_code" == "{{app_code}}"

POST {{base}}/api/admin/chat/threads/{{thread_id}}/messages
Authorization: Bearer {{staff_access}}
Content-Type: application/json
{
  "body": "Hồ sơ {{app_code}} đã duyệt, nhờ trưởng phòng theo dõi"
}
HTTP 201
[Captures]
message_id: jsonpath "$.id"
[Asserts]
jsonpath "$.thread_id" == {{thread_id}}
jsonpath "$.sender_id" == {{staff_id}}

# --- 17. Trưởng phòng (là participant sau tin đầu tiên của thread hồ sơ) có đúng 1 tin chưa đọc ---
GET {{base}}/api/admin/chat/unread-count
Authorization: Bearer {{manager_access}}
HTTP 200
[Asserts]
jsonpath "$.total" == 1

# --- 18. Trưởng phòng đánh dấu đã đọc tới tin vừa nhận (204) thì chưa đọc về 0 ---
PUT {{base}}/api/admin/chat/threads/{{thread_id}}/read
Authorization: Bearer {{manager_access}}
Content-Type: application/json
{
  "last_read_message_id": {{message_id}}
}
HTTP 204

GET {{base}}/api/admin/chat/unread-count
Authorization: Bearer {{manager_access}}
HTTP 200
[Asserts]
jsonpath "$.total" == 0
