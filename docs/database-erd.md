# Thiết kế cơ sở dữ liệu — Public Service Management System

> v15.9 · 2026-11-29 · PostgreSQL 17 · migration SQL có version (golang-migrate, `backend/migrations`) · 17 bảng
> v2: tách tài khoản công dân (`citizens`, đăng nhập bằng CCCD) và tài khoản cán bộ (`staff_accounts`, đăng nhập bằng email, do super admin cấp).
> v3: chốt với mentor — trưởng phòng là tài khoản manager (`departments.leader_id`); luồng xử lý theo chuyển tiếp (forward) + bước trả kết quả.
> v4: phòng ban xóa mềm (`departments.deleted_at`, migration 000006); mã phòng ban và trưởng phòng chỉ phải duy nhất trong các phòng chưa xóa.
> v5: lĩnh vực (`service_categories`) thêm `sort_order`, `description`, xóa mềm (migration 000007); `service_types.form_fields` có định dạng và giới hạn cố định (mục 4); quản lý dịch vụ / phụ trách dịch vụ (D27–D29).
> v6: danh mục dịch vụ công khai (phase 09): extension `unaccent` (migration 000008) cho tìm không dấu theo mã / tên dịch vụ (D30); không đổi bảng / cột, sơ đồ giữ nguyên.
> v7: quản lý tài khoản công dân / cán bộ (phase 10): xóa mềm cán bộ dọn đủ tham chiếu kể cả `department_id`, luôn còn ≥ 1 super admin hoạt động, mã lỗi `stale_update` tách khỏi `conflict` (D31–D34); không đổi bảng / cột, sơ đồ giữ nguyên.
> v8: review PR #29: index GIN trigram (`pg_trgm`, hàm `f_unaccent`, migration 000009) cho tìm tài khoản ở trang quản trị (D35); `updated_at` của tài khoản chỉ đổi khi sửa hồ sơ, mở khóa thu hồi mọi phiên cũ (D36); không đổi bảng / cột, sơ đồ giữ nguyên.
> v9: hồ sơ cá nhân công dân (phase 11): không đổi bảng / cột, sơ đồ giữ nguyên; công dân tự sửa hồ sơ qua `PUT /api/me/profile`, ghi log `citizen.update` (D37).
> v10: công dân nộp hồ sơ (phase 12): migration 000010 thêm `applications.form_fields` (bản chụp các trường đang bật lúc nộp) và `application_documents.field_key` (tệp thuộc trường file nào); mã hồ sơ, tự giao, thứ tự khóa, email xác nhận (D38–D42).
> v11: API thông báo công dân (phase 13): không đổi bảng / cột, sơ đồ giữ nguyên; đọc / đánh dấu đã đọc thông báo, công tắc `email_notifications`, template 4 loại (D43).
> v12: API hồ sơ của tôi (phase 14): không đổi bảng / cột, sơ đồ giữ nguyên; package `backend/internal/workflow` hiện thực bảng thao tác mục 4, công dân xem chi tiết / tải tài liệu / nộp bổ sung, log `application.supplement` (D44–D46).
> v13: quản lý hồ sơ phía cán bộ (phase 15): migration 000011 thêm `applications.assignee_seen_at` (NULL = người đang giữ chưa mở xem, cho badge "hồ sơ mới") + index `idx_applications_assignee_unseen`; phạm vi xem hồ sơ theo role, danh sách 3 tab, xóa mềm hồ sơ đã trả kết quả (super admin), thông báo của hồ sơ đã xóa mềm bị ẩn khỏi công dân, sửa D43 (D47–D50).
> v14: xử lý hồ sơ phía cán bộ (phase 16): không đổi bảng / cột, không migration, sơ đồ giữ nguyên; sửa luật mục 4 (duyệt được ở received, reject được ở supplement_required, forward thêm manager phòng người đang giữ), xóa phòng ban bị chặn khi thành viên còn giữ hồ sơ phòng khác (D51-D54).
> v15: export / import CSV (phase 17 + 18): không đổi bảng / cột, không migration, sơ đồ giữ nguyên; cột CSV chung, import tất cả hoặc không, mặc định khi import, tương thích Excel, export stream, thêm 9 action activity log (D55–D59).
> v15.1: issue #36: nộp bổ sung ghi dòng `applications` một lần (`UpdateStatusFields`, gộp `status` + `assignee_seen_at`), bỏ `UpdateStatusIf` / `ResetAssigneeSeen`; không đổi bảng / cột (D49, D52).
> v15.2: issue #32 (cứng hóa nộp hồ sơ): migration 000012 thêm `applications.idempotency_key` + unique index `idx_applications_citizen_idempotency`; khóa chống nộp trùng, giới hạn upload trong Redis, dọn tệp mồ côi, hàng đợi email có giới hạn (D60–D63).
> v15.3: phase 19 (rà activity log): công dân tự đăng ký (`POST /api/auth/register`) ghi log `citizen.register`; không đổi bảng / cột, không migration (D64).
> v15.4: email có template HTML + email tạo tài khoản (D66); không đổi bảng / migration.
> v15.5: issue #43 (bước expand): migration 000013 thêm bảng `refresh_tokens` (refresh token xoay vòng, lưu sha256, không FK tới tài khoản); access token ký EdDSA; thêm action `auth.token_reuse` (D67).
> v15.6: issue #47 (notification-service): thêm DB riêng `notification_service` với bảng `processed_events` (mục 3, cuối từ điển); không đổi `public_service`, 13 bảng và sơ đồ giữ nguyên.
> v15.7: issue #48 (transactional outbox): migration 000014 thêm bảng `outbox_events` (mục 3, sau `refresh_tokens`) + 3 index partial; relay trong API đẩy event sang RabbitMQ. Bảng không có FK nên không vẽ trong sơ đồ mục 2 (sơ đồ vẫn 13 bảng).
> v15.8: issue #49 (email qua notification-service): DB `notification_service` thêm bảng `email_deliveries` (migration 000002); `public_service` không đổi bảng / cột. `notifications.emailed_at` giữ nghĩa, nay có thể do event `notification.emailed` ghi; payload `notification.created` mang email người nhận (D68).
> v15.9: issue #51 (chat nội bộ): migration 000015 thêm `chat_threads`, `chat_participants`, `chat_messages` (mục 3, sau `outbox_events`) + 4 index. Các bảng chat không vẽ trong sơ đồ mục 2 (vẫn 13 bảng ở sơ đồ). Chat không ghi activity log (D69).

**Sơ đồ quan hệ:** [Xem trên mermaid.live](https://mermaid.live/view#pako:eNrtWVlv2zgQ_iuEn7aAk9jxZoN0sU8NFgv0QIGiBXZhgKDEkcRGIlWKSus2_e87PGRJ1mGn6KJ9WD8kNsXhMfPNN4e-LGLFYfGULEDfCpZqVmwlwQ-HkmlTgDQVeVBnZ-oLqQxLEsriWNV29CnZLjJW-eHtwosdzHGSD73FrFgOjFeNSG-nB78T6HsRAzW7EryEhhjEPcwJsbLMRcyMUNLLlFrFUFWtULMsToJUaQEzG6Za1WU1da2-FKsqkcr2ekKSOGM6BaKSw739DkcWyJjkOXAS7RrxWBjxGeT0Zas6KoSp5uwwIiUq4veGo2cdyLoBPGSidCPYmUPxBKauZuTjWmu8MfET55cYHJ9mojLehHatRKuCXBCjRpYZOwHlKq5bfTNjWJzB6do7kK_LXCGiiYaqxA3h1FP0L2E0i-8ecYa-NIvNN8s23mVt-ZFpPoU6qYxIekY89Mv-jdWEFItUbazIwTZf_G_7iUQqEByCk9fP29F7pq1nNRJUcCrrIgJN3j7HdZ89e3ZL1pek2tZr4OslMdt6tQImCf5fr9f272ojUyIzO4PxcknuMjsn-RVHnRhw1lymu2OJfvJRaU6R8rLOMZXK7fpFXRmKE2UKtJnqTFoD7iAI4wWygnG7rtWFKEqlzdg-SZ3nVLIC2kcc6cr9oSqhkdAmG4qlIDlqYbsoWA7kgSQQviiTgR69EOiCSYQwZZwjcCsUbrS0hjhiyGHu2w0xVkXraOW0ylFRRjudjSrq6Gq5aIziR65HT5cpCWjU4RO8mMi9uRsrSn9Cb8TIrb5W3VUbKzlZ2sfjdsEhYXVuiDXW2Fk8DXkXQ6yjUnMV3wHvzjWiAJxXlOYzyRliIVeIX8rM-JQ9mjxkOE7sKYxfCVL4yxmHUPx2U5PcfbnG8FJ7hIupM8QaEDB88gB1yWefc8jBNOeqVGLCSLPf11GiOdl_O0Y86qL_gTdWNaI_-GTstrkqLxC1cKpL9mA66QPDBxrPZxVq1YY4QgdkKZ7kwZ-IuhN9KwSDxtvMCNmR_On8BC9A_nAeaN2Yobt4_NzEeAPnOZfWc5j8H9K9zPL0eIRJ9ChbjcNmgI-wus2LEQaN3RzNNryboIU6xvolYOfJj2aAYU79fbRmywR7_csbmZF7q4JkHfcuC5_smapYi9JSefvEbllhfKUIRxcUjYMb3PgAnKxJJlzo2fjIYQPUT6JGn3J_b9xNq8o90fChFho85rH6cHjb2HRotWaYRUVBW3Vw4KgOrIluKz2RlCNMFCCx83g-hahivyP5UCOJG7drlJT7UNCjJ7tEqPCETKnVOeVsN3SqBCyW3r26XZIVsmDhL3Mlgzf1SfR9pWRk0-CCJgJyfpjHIBZlmnlcMjeP6CafScdSDlFRz9k_Bby6heYQZL1oTh3klmOW64J1bNrcBb_OlHlfJgD--nlbafBlx-pLcn5-PhYvA4FIb-FNCyZkznceANfmEE0tZYyaMRGS5VOXeLzP4vH-enP2N35evry9PVutEFKbMS_alzqnmOJEP_MuvjY2_NpEPp7z46ZD0OYTabceECFzQwcgqdMtJOSAQ2Zymu6JO96HsGc2Nw_r5cFoNRI2qK6DHvPeyHHHRoYCBK5K0ourtp5pLxA1GcqsYgJrVlg12GoCBk_eQ-ygjeCvenTb8QzfsZl37ljwmecaTK1l4_32Vvam5M5D3SCN-pFlm1uvEptbz1inu_7e8BWA9Ju8evviBZLoIQL2dm9zzMJnLeQTFN316xpRhLfCAtiAjHf0Dnbtup1iPPXFuGjGNuwHh-jx9s9Rt2-cqCM94cqH7NvL3fd64Y7SLptmwkZ4qAIbLRzuhORNdxCtqaSvNcrcRXv8cdiy6hU-1oeCgQY-kwgsZVwaANc-Ev5OwmEjn-_jRjjvwsVZ74IBd2J8sxwmqizbqmKulBtrfRQ28lv-G2oUiZNGOwPVN8emtk_2Aw2dMRU6Wf0MOKyHkVGUolfwHbhn2yj5JXT4bLM05MKpwOUHdPdktLfjWG3fbbZ9prDcg0siUbO0h67eD9SMVq549QTpvlgGo55K8bdvpNJZUGpV0JHY0Tw3auyp42VL1RbKWPUHjSQSFeHvzglXpzJMAEq_kXQqQOYD-gA-ARosykfVYYHfyY56Oqchseet8vle-_28d7-cMPlhOIsU300FIDZNq67HM0O7U95ns2Vhdrbd8IisCsWUpkEbQcVWGd2XU101u-nCcmMn5qA9FlNLh5Ry367ae8ykew685p53zXvunWhMAm1nNTBKauGZ4KeUd82CoqSDnsMJttCQoExGjboDuX-bdzDqXwOUOYt7b6wOZh33DuRpRtxs19XzKXKVscur39o4o9lHP2eQUySsEPnOm9TnHjem7S6d0lx0amxo-RFI2vP4DJbC5H2T7B505UHhz7qOybFW2RQ5wacSfbya9LOgmGPTtDKDLGkfYLx1MZaGxpS1QJNnojJDcl5MHVHDPUp04LVYkkVhX0AIbt89O3DYNg3S1nbxtO3J2wXdZFYb9WYnY3xou7g4olWdZvgzYXllf_ssL7zDbqeVTP6jVDPw9V_kbyIN) · [Mở bản chỉnh sửa](https://mermaid.live/edit#pako:eNrtWVlv2zgQ_iuEn7aAk9jxZoN0sU8NFgv0QIGiBXZhgKDEkcRGIlWKSus2_e87PGRJ1mGn6KJ9WD8kNsXhMfPNN4e-LGLFYfGULEDfCpZqVmwlwQ-HkmlTgDQVeVBnZ-oLqQxLEsriWNV29CnZLjJW-eHtwosdzHGSD73FrFgOjFeNSG-nB78T6HsRAzW7EryEhhjEPcwJsbLMRcyMUNLLlFrFUFWtULMsToJUaQEzG6Za1WU1da2-FKsqkcr2ekKSOGM6BaKSw739DkcWyJjkOXAS7RrxWBjxGeT0Zas6KoSp5uwwIiUq4veGo2cdyLoBPGSidCPYmUPxBKauZuTjWmu8MfET55cYHJ9mojLehHatRKuCXBCjRpYZOwHlKq5bfTNjWJzB6do7kK_LXCGiiYaqxA3h1FP0L2E0i-8ecYa-NIvNN8s23mVt-ZFpPoU6qYxIekY89Mv-jdWEFItUbazIwTZf_G_7iUQqEByCk9fP29F7pq1nNRJUcCrrIgJN3j7HdZ89e3ZL1pek2tZr4OslMdt6tQImCf5fr9f272ojUyIzO4PxcknuMjsn-RVHnRhw1lymu2OJfvJRaU6R8rLOMZXK7fpFXRmKE2UKtJnqTFoD7iAI4wWygnG7rtWFKEqlzdg-SZ3nVLIC2kcc6cr9oSqhkdAmG4qlIDlqYbsoWA7kgSQQviiTgR69EOiCSYQwZZwjcCsUbrS0hjhiyGHu2w0xVkXraOW0ylFRRjudjSrq6Gq5aIziR65HT5cpCWjU4RO8mMi9uRsrSn9Cb8TIrb5W3VUbKzlZ2sfjdsEhYXVuiDXW2Fk8DXkXQ6yjUnMV3wHvzjWiAJxXlOYzyRliIVeIX8rM-JQ9mjxkOE7sKYxfCVL4yxmHUPx2U5PcfbnG8FJ7hIupM8QaEDB88gB1yWefc8jBNOeqVGLCSLPf11GiOdl_O0Y86qL_gTdWNaI_-GTstrkqLxC1cKpL9mA66QPDBxrPZxVq1YY4QgdkKZ7kwZ-IuhN9KwSDxtvMCNmR_On8BC9A_nAeaN2Yobt4_NzEeAPnOZfWc5j8H9K9zPL0eIRJ9ChbjcNmgI-wus2LEQaN3RzNNryboIU6xvolYOfJj2aAYU79fbRmywR7_csbmZF7q4JkHfcuC5_smapYi9JSefvEbllhfKUIRxcUjYMb3PgAnKxJJlzo2fjIYQPUT6JGn3J_b9xNq8o90fChFho85rH6cHjb2HRotWaYRUVBW3Vw4KgOrIluKz2RlCNMFCCx83g-hahivyP5UCOJG7drlJT7UNCjJ7tEqPCETKnVOeVsN3SqBCyW3r26XZIVsmDhL3Mlgzf1SfR9pWRk0-CCJgJyfpjHIBZlmnlcMjeP6CafScdSDlFRz9k_Bby6heYQZL1oTh3klmOW64J1bNrcBb_OlHlfJgD--nlbafBlx-pLcn5-PhYvA4FIb-FNCyZkznceANfmEE0tZYyaMRGS5VOXeLzP4vH-enP2N35evry9PVutEFKbMS_alzqnmOJEP_MuvjY2_NpEPp7z46ZD0OYTabceECFzQwcgqdMtJOSAQ2Zymu6JO96HsGc2Nw_r5cFoNRI2qK6DHvPeyHHHRoYCBK5K0ourtp5pLxA1GcqsYgJrVlg12GoCBk_eQ-ygjeCvenTb8QzfsZl37ljwmecaTK1l4_32Vvam5M5D3SCN-pFlm1uvEptbz1inu_7e8BWA9Ju8evviBZLoIQL2dm9zzMJnLeQTFN316xpRhLfCAtiAjHf0Dnbtup1iPPXFuGjGNuwHh-jx9s9Rt2-cqCM94cqH7NvL3fd64Y7SLptmwkZ4qAIbLRzuhORNdxCtqaSvNcrcRXv8cdiy6hU-1oeCgQY-kwgsZVwaANc-Ev5OwmEjn-_jRjjvwsVZ74IBd2J8sxwmqizbqmKulBtrfRQ28lv-G2oUiZNGOwPVN8emtk_2Aw2dMRU6Wf0MOKyHkVGUolfwHbhn2yj5JXT4bLM05MKpwOUHdPdktLfjWG3fbbZ9prDcg0siUbO0h67eD9SMVq549QTpvlgGo55K8bdvpNJZUGpV0JHY0Tw3auyp42VL1RbKWPUHjSQSFeHvzglXpzJMAEq_kXQqQOYD-gA-ARosykfVYYHfyY56Oqchseet8vle-_28d7-cMPlhOIsU300FIDZNq67HM0O7U95ns2Vhdrbd8IisCsWUpkEbQcVWGd2XU101u-nCcmMn5qA9FlNLh5Ry367ae8ykew685p53zXvunWhMAm1nNTBKauGZ4KeUd82CoqSDnsMJttCQoExGjboDuX-bdzDqXwOUOYt7b6wOZh33DuRpRtxs19XzKXKVscur39o4o9lHP2eQUySsEPnOm9TnHjem7S6d0lx0amxo-RFI2vP4DJbC5H2T7B505UHhz7qOybFW2RQ5wacSfbya9LOgmGPTtDKDLGkfYLx1MZaGxpS1QJNnojJDcl5MHVHDPUp04LVYkkVhX0AIbt89O3DYNg3S1nbxtO3J2wXdZFYb9WYnY3xou7g4olWdZvgzYXllf_ssL7zDbqeVTP6jVDPw9V_kbyIN) · [Ảnh PNG](./images/database-erd.png)

## 1. Phân tích yêu cầu

### 1.1 Tác nhân và tài khoản

| Tác nhân | Việc chính | Tài khoản |
|---|---|---|
| Công dân | Đăng ký, cập nhật hồ sơ cá nhân, nộp hồ sơ, tra cứu tiến trình, nhận thông báo | `citizens` |
| Staff | Kiểm tra hồ sơ được giao; yêu cầu bổ sung; từ chối khi tài liệu lỗi; chuyển tiếp; trả kết quả | `staff_accounts` (role=staff) |
| Manager | Duyệt / từ chối hồ sơ được chuyển tới; điều phối hồ sơ trong phòng ban; trưởng phòng là một manager | `staff_accounts` (role=manager) |
| Super Admin | Cấp tài khoản cán bộ, quản lý công dân, danh mục dịch vụ, phòng ban, log, import/export | `staff_accounts` (role=super_admin) |

| | Tài khoản công dân | Tài khoản cán bộ (tài khoản công việc) |
|---|---|---|
| Bảng | `citizens` | `staff_accounts` |
| Tên đăng nhập | Số CCCD (12 chữ số) | Email |
| Tạo bởi | Tự đăng ký; super admin tạo hộ; import CSV | Chỉ super admin (hoặc import CSV) |
| Mật khẩu ban đầu | Tự đặt khi đăng ký; do admin cấp khi tạo hộ / import | Super admin cấp |
| Bắt đổi mật khẩu lần đầu | Khi admin tạo hộ / import | Luôn luôn (cả khi super admin reset) |
| API | `/api/...` (token `typ=citizen`) | `/api/admin/...` (token `typ=staff`) |

Một người có thể có **cả hai** tài khoản (cán bộ vẫn là công dân); hai tài khoản độc lập, không liên kết.

### 1.2 Thực thể rút ra từ requirement

| Requirement | Bảng |
|---|---|
| Công dân (họ tên, ngày sinh, giới tính, CCCD, địa chỉ thường trú, SĐT, email) | `citizens` |
| Cán bộ xử lý / quản trị | `staff_accounts` |
| Cơ quan / phòng ban (name, code, address, leader) | `departments` (leader = tài khoản manager) |
| Lĩnh vực (hành chính công, giáo dục, y tế, xây dựng, tài nguyên…) | `service_categories` |
| Loại dịch vụ (name, code, description, processing_time, fee, responsible_department) | `service_types` |
| Gán dịch vụ cho cán bộ phụ trách | `service_assignments` |
| Hồ sơ dịch vụ (mã tự sinh, thông tin theo từng dịch vụ) | `applications` |
| Tài liệu nộp, tài liệu bổ sung, tài liệu phản hồi | `application_documents` |
| Trạng thái xử lý | `application_statuses` |
| Lịch sử cập nhật / tiến trình xử lý | `application_histories` |
| Thông báo (tiếp nhận, yêu cầu bổ sung, kết quả) | `notifications` |
| Activity log | `activity_logs` |

### 1.3 Quy tắc nghiệp vụ tác động tới dữ liệu

| # | Quy tắc | Cách thể hiện trong DB |
|---|---|---|
| BR1 | Công dân đăng nhập bằng CCCD 12 số; không sửa CCCD sau khi tạo. Không nhận CMND 9 số (hết hiệu lực từ 01/01/2025 theo Luật Căn cước 2023) | `citizens.citizen_id_number` UNIQUE; API không cập nhật cột này (`PUT /api/me/profile` gửi CCCD khác bản lưu → 422) |
| BR2 | Cán bộ đăng nhập bằng email; chỉ super admin tạo tài khoản cán bộ, cán bộ không tự đăng ký; email không sửa được sau khi tạo (D33) | `staff_accounts.email` UNIQUE không phân biệt hoa thường (`lower(email)`); không có API đăng ký cho cán bộ, API sửa không nhận email |
| BR3 | Mật khẩu do admin cấp phải đổi ở lần đăng nhập đầu | `must_change_password` trên cả 2 bảng tài khoản |
| BR4 | Nộp hồ sơ → sinh mã tự động, không trùng | `applications.code` UNIQUE, lấy từ sequence `application_code_seq` |
| BR5 | Mỗi dịch vụ có bộ thông tin riêng | `service_types.form_fields` (định nghĩa) + `applications.form_data` (dữ liệu) + `applications.form_fields` (bản chụp lúc nộp), kiểu JSONB |
| BR6 | Luồng: received → processing → (supplement_required ⇄ processing) → approved / rejected → trả kết quả (xem mục 4) | `applications.status` FK `application_statuses`; `applications.returned_at`; mỗi thao tác ghi 1 dòng `application_histories` |
| BR7 | Staff thao tác trên hồ sơ đang giữ, xem lại hồ sơ đã từng xử lý; Manager thấy hồ sơ của phòng ban hoặc đang nằm ở cán bộ trong phòng ban; Super Admin thấy tất cả | `applications.assignee_id`, `applications.department_id`, `staff_accounts.department_id`, `application_histories.staff_account_id` |
| BR8 | Không xóa dịch vụ khi còn hồ sơ chưa trả kết quả (D27); không xóa lĩnh vực khi còn dịch vụ chưa xóa, kể cả đang tắt; không xóa phòng ban khi còn hồ sơ chưa trả kết quả của phòng hoặc khi thành viên còn giữ hồ sơ chưa trả của phòng khác (D53) (còn cán bộ / dịch vụ thì service gỡ và tắt trong cùng transaction, D24) | FK `RESTRICT` + kiểm tra ở service |
| BR9 | Từ chối phải có lý do | CHECK `status <> 'rejected' OR rejection_reason IS NOT NULL` |
| BR10 | Công dân bật/tắt email thông báo | `citizens.email_notifications` |
| BR11 | Ghi lại mọi thao tác quan trọng của cả công dân và cán bộ; cho phép xóa log cũ | `activity_logs` (độc lập, xóa theo `created_at`) |
| BR12 | Khóa tài khoản: người đang đăng nhập bị 403 `account_locked` ở request kế tiếp; mở khóa thu hồi mọi phiên cũ, người dùng đăng nhập lại (D36); super admin không tự khóa / cấp lại mật khẩu / xóa / đổi vai trò mình, và luôn còn ≥ 1 super admin hoạt động (D31) | `status = 'locked'` trên cả 2 bảng tài khoản; kiểm ở service |
| BR13 | Hồ sơ chuyển giữa cán bộ bằng thao tác chuyển tiếp: chọn người nhận + tin nhắn | `applications.assignee_id` = người đang giữ; `application_histories` (action forward, `recipient_id`, `note`) |
| BR14 | Trưởng phòng là một tài khoản manager; mỗi manager làm trưởng tối đa 1 phòng (không tính phòng đã xóa) | `departments.leader_id` UNIQUE WHERE `deleted_at IS NULL`, FK staff_accounts |
| BR15 | Hồ sơ mới tự giao cho staff phụ trách dịch vụ có ít hồ sơ đang mở nhất; không có → trưởng phòng | `service_assignments`, `departments.leader_id` |
| BR16 | Sau khi duyệt / từ chối, hồ sơ tự trả kết quả (email kết quả gửi xong, hoặc ngay nếu công dân không nhận email) → hồ sơ đóng; người đang giữ bấm trả kết quả chỉ là dự phòng (D65) | `applications.returned_at` |
| BR17 | Cán bộ (staff / manager) thuộc tối đa 1 phòng ban; thêm người đang ở phòng khác = chuyển phòng; không gỡ / chuyển người còn giữ hồ sơ chưa trả kết quả hoặc đang là trưởng phòng cũ (D25) | `staff_accounts.department_id`; kiểm ở service, khóa `departments` rồi `staff_accounts` (`FOR UPDATE`) |
| BR18 | Cán bộ phụ trách dịch vụ phải là staff / manager đang hoạt động của đúng phòng tiếp nhận dịch vụ; xóa dịch vụ hoặc chuyển dịch vụ sang phòng khác thì bỏ hết phụ trách (D28) | `service_assignments`; kiểm ở service, khóa theo thứ tự lĩnh vực / phòng ban (`FOR SHARE`) → cán bộ → dịch vụ (`FOR UPDATE`) (D29) |
| BR19 | Định nghĩa form của dịch vụ có định dạng cố định, kiểm khi tạo / sửa dịch vụ; hồ sơ giữ phòng ban lúc nộp nên đổi phòng của dịch vụ không làm lệch hồ sơ cũ | `service_types.form_fields` (mục 4); `applications.department_id` (D8) |

## 2. Sơ đồ quan hệ (ERD)

[![Sơ đồ quan hệ dữ liệu](./images/database-erd.png)](./images/database-erd.png)

Bấm vào ảnh để xem cỡ đầy đủ. Ảnh được sinh từ khối Mermaid bên dưới bằng `make erd`.

<details>
<summary>Mã nguồn Mermaid (sửa ở đây rồi chạy <code>make erd</code>)</summary>

```mermaid
erDiagram
    departments |o--o{ staff_accounts : "has staff"
    staff_accounts |o--o| departments : "leads"
    departments ||--o{ service_types : "receives"
    departments ||--o{ applications : "processes"
    service_categories ||--o{ service_types : "groups"
    staff_accounts ||--o{ service_assignments : "in charge of"
    service_types ||--o{ service_assignments : "handled by"
    citizens ||--o{ applications : "submits"
    staff_accounts |o--o{ applications : "is assignee of"
    service_types ||--o{ applications : "applied for"
    application_statuses ||--o{ applications : "current status"
    application_statuses |o--o{ application_histories : "from / to"
    applications ||--o{ application_documents : "attaches"
    staff_accounts |o--o{ application_documents : "uploads response"
    applications ||--o{ application_histories : "tracks"
    staff_accounts |o--o{ application_histories : "acts"
    staff_accounts |o--o{ application_histories : "receives forward"
    citizens ||--o{ notifications : "receives"
    applications |o--o{ notifications : "about"

    citizens {
        bigint id PK
        varchar citizen_id_number UK "CCCD 12 số, tên đăng nhập, không sửa"
        varchar password_hash
        boolean must_change_password "true khi admin tạo/import"
        varchar full_name
        date date_of_birth
        varchar gender "male | female | other"
        varchar permanent_address "địa chỉ thường trú"
        varchar address "địa chỉ liên hệ"
        varchar phone UK
        varchar email UK "nhận thông báo"
        boolean email_notifications "default true"
        varchar status "active | locked"
        timestamptz last_login_at
        timestamptz password_changed_at "đổi mật khẩu lần cuối"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    staff_accounts {
        bigint id PK
        varchar email UK "tên đăng nhập"
        varchar password_hash
        boolean must_change_password "true khi super admin cấp/reset"
        varchar full_name
        varchar phone
        varchar address
        varchar role "staff | manager | super_admin"
        varchar status "active | locked"
        bigint department_id FK "null = chưa thuộc phòng ban"
        timestamptz last_login_at
        timestamptz password_changed_at "đổi mật khẩu lần cuối"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    departments {
        bigint id PK
        varchar code UK
        varchar name
        varchar address
        bigint leader_id FK "trưởng phòng (manager)"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    service_categories {
        bigint id PK
        varchar code UK
        varchar name "lĩnh vực"
        text description
        int sort_order "thứ tự hiển thị"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    service_types {
        bigint id PK
        varchar code UK
        varchar name
        text description
        text requirements "hồ sơ, biểu mẫu cần nộp"
        bigint category_id FK
        bigint department_id FK "cơ quan tiếp nhận"
        int processing_time_days
        bigint fee "VND, 0 = miễn phí"
        jsonb form_fields "định nghĩa form riêng"
        boolean is_active
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    service_assignments {
        bigint staff_account_id PK, FK
        bigint service_type_id PK, FK
        timestamptz created_at
    }
    application_statuses {
        varchar code PK "received, processing, ..."
        varchar name "nhãn tiếng Việt"
        int sort_order
        boolean is_final
    }
    applications {
        bigint id PK
        varchar code UK "HS-YYYYMMDD-000123"
        bigint citizen_id FK
        bigint service_type_id FK
        bigint department_id FK "chốt lúc nộp"
        bigint assignee_id FK "người đang giữ hồ sơ"
        varchar status FK
        jsonb form_data "dữ liệu theo form_fields"
        jsonb form_fields "bản chụp trường đang bật lúc nộp"
        text result_note
        text rejection_reason
        timestamptz submitted_at
        timestamptz decided_at
        timestamptz returned_at "trả kết quả, đóng hồ sơ"
        timestamptz assignee_seen_at "NULL = người giữ chưa mở xem"
        uuid idempotency_key "NULL = không gửi khóa"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    application_documents {
        bigint id PK
        bigint application_id FK
        bigint staff_account_id FK "null = công dân tải lên"
        varchar kind "submission | supplement | response"
        varchar field_key "trường file của form; null = bổ sung / phản hồi"
        varchar file_name
        varchar storage_path
        varchar mime_type
        bigint size_bytes
        timestamptz created_at
    }
    application_histories {
        bigint id PK
        bigint application_id FK
        bigint staff_account_id FK "null = công dân thao tác"
        bigint recipient_id FK "người nhận (forward / tự giao lúc nộp)"
        varchar action "submit | forward | request_supplement | supplement | approve | reject | return_result | upload_response"
        varchar from_status FK
        varchar to_status FK
        text note "tin nhắn / lý do"
        timestamptz created_at
    }
    notifications {
        bigint id PK
        bigint citizen_id FK
        bigint application_id FK "nullable"
        varchar type "received | supplement_required | approved | rejected"
        varchar title
        text body
        timestamptz read_at
        timestamptz emailed_at
        timestamptz created_at
    }
    activity_logs {
        bigint id PK
        varchar actor_type "citizen | staff"
        bigint actor_id "không FK"
        varchar actor_name "tên lúc thao tác"
        varchar action "vd application.submit"
        varchar entity_type
        bigint entity_id
        text description
        varchar ip_address
        timestamptz created_at
    }
    refresh_tokens |o--o| refresh_tokens : "replaced by"
    refresh_tokens {
        bigint id PK
        bytea token_hash UK "sha256 của raw token"
        uuid family_id "một lần đăng nhập"
        text account_type "citizen | staff"
        bigint account_id "không FK"
        bigint password_version "mốc đổi mật khẩu"
        timestamptz expires_at
        timestamptz family_expires_at
        timestamptz rotated_at
        bigint replaced_by FK "token kế nhiệm"
        timestamptz revoked_at
    }
```

</details>

## 3. Từ điển dữ liệu

Quy ước: mọi `id` là `bigserial` (bigint + sequence); thời gian dùng `timestamptz`; ✓ ở cột Null = cho phép null. `created_at` / `updated_at` do GORM điền khi ghi, DB cho phép null. Cột thật nằm trong `backend/migrations`, test `TestSchema_ModelsMatchTables` giữ struct và bảng khớp nhau.

### citizens — tài khoản công dân
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| citizen_id_number | varchar(12) | | UNIQUE trong các bản chưa xóa; CHECK khớp `^[0-9]{12}$` (CCCD 12 chữ số); tên đăng nhập; không sửa |
| password_hash | varchar(255) | | bcrypt |
| must_change_password | boolean | | app đặt false khi tự đăng ký; true khi admin tạo hộ / import |
| full_name | varchar(255) | | |
| date_of_birth | date | | |
| gender | varchar(10) | | CHECK in (male, female, other) |
| permanent_address | varchar(500) | | địa chỉ thường trú |
| address | varchar(500) | ✓ | địa chỉ liên hệ |
| phone | varchar(20) | | bắt buộc; UNIQUE trong các bản chưa xóa; lưu dạng `0...` (`+84` đổi về `0`) |
| email | varchar(255) | | UNIQUE theo `lower(email)` trong các bản chưa xóa; nhận thông báo; lưu chữ thường |
| email_notifications | boolean | | app đặt true khi tạo |
| status | varchar(20) | | CHECK in (active, locked), mặc định active |
| last_login_at | timestamptz | ✓ | |
| password_changed_at | timestamptz | ✓ | mốc thu hồi phiên gần nhất: đổi / cấp lại mật khẩu hoặc mở khóa (cắt về micro giây); token ghi mốc này lúc ký (claim `pwv`), khác mốc hiện tại thì bị từ chối (D22, D36) |
| created_at, updated_at | timestamptz | | `updated_at` là phiên bản hồ sơ cho khóa lạc quan khi super admin sửa: khóa / mở khóa / mật khẩu / đăng nhập không đổi nó (D36) |
| deleted_at | timestamptz | ✓ | soft delete |

### staff_accounts — tài khoản cán bộ (tài khoản công việc)
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| email | varchar(255) | | UNIQUE theo `lower(email)` trong các bản chưa xóa; tên đăng nhập; lưu dạng chữ thường, đăng nhập so `lower(email) = lower(?)` |
| password_hash | varchar(255) | | bcrypt |
| must_change_password | boolean | | app đặt true khi tạo; bật lại khi super admin reset |
| full_name | varchar(255) | | |
| phone | varchar(20) | ✓ | |
| address | varchar(500) | ✓ | |
| role | varchar(20) | | CHECK in (staff, manager, super_admin) |
| status | varchar(20) | | CHECK in (active, locked), mặc định active |
| department_id | bigint | ✓ | FK departments (RESTRICT); null = chưa thuộc phòng ban (super_admin, hoặc cán bộ đã bị gỡ khỏi phòng ban). Bắt buộc chọn khi tạo staff/manager; cán bộ chưa có phòng ban không được giao dịch vụ / hồ sơ |
| last_login_at | timestamptz | ✓ | |
| password_changed_at | timestamptz | ✓ | mốc thu hồi phiên gần nhất: đổi / cấp lại mật khẩu hoặc mở khóa (cắt về micro giây); token ghi mốc này lúc ký (claim `pwv`), khác mốc hiện tại thì bị từ chối (D22, D36) |
| created_at, updated_at | timestamptz | | `updated_at` là phiên bản hồ sơ cho khóa lạc quan khi super admin sửa: khóa / mở khóa / mật khẩu / đăng nhập không đổi nó (D36) |
| deleted_at | timestamptz | ✓ | soft delete |

### departments — cơ quan / phòng ban
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(50) | | UNIQUE theo `lower(code)` trong các bản chưa xóa (dùng lại được mã của phòng đã xóa) |
| name | varchar(255) | | |
| address | varchar(500) | ✓ | |
| leader_id | bigint | ✓ | FK staff_accounts (RESTRICT), UNIQUE trong các bản chưa xóa; trưởng phòng, phải là manager (chưa xóa) của phòng ban này |
| created_at, updated_at | timestamptz | | `updated_at` dùng làm khóa lạc quan khi sửa (D26) |
| deleted_at | timestamptz | ✓ | soft delete |

### service_categories — lĩnh vực
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(50) | | UNIQUE theo `lower(code)` trong các bản chưa xóa |
| name | varchar(255) | | |
| description | text | ✓ | mô tả lĩnh vực |
| sort_order | integer | | mặc định 0, CHECK ≥ 0 (`chk_service_categories_sort_order`); danh sách xếp theo `sort_order` rồi tên |
| created_at, updated_at | timestamptz | | `updated_at` dùng làm khóa lạc quan khi sửa (như phòng ban, D26) |
| deleted_at | timestamptz | ✓ | soft delete |

### service_types — loại dịch vụ công
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(50) | | UNIQUE theo `lower(code)` trong các bản chưa xóa; tìm kiếm so khớp không dấu (D30) |
| name | varchar(255) | | tìm kiếm so khớp không dấu (D30) |
| description | text | ✓ | mô tả dịch vụ |
| requirements | text | ✓ | ghi chú tự do cho công dân (giấy tờ, biểu mẫu cần chuẩn bị); không dùng để kiểm hồ sơ, tài liệu bắt buộc khai bằng trường `file` trong `form_fields` |
| category_id | bigint | | FK service_categories (RESTRICT) |
| department_id | bigint | | FK departments (RESTRICT), cơ quan tiếp nhận |
| processing_time_days | bigint | | CHECK > 0, thời hạn xử lý (ngày) |
| fee | bigint | | CHECK ≥ 0, lệ phí VND, 0 = miễn phí |
| form_fields | jsonb | | mặc định `[]`; mảng ≤ 20 trường, định dạng và ràng buộc ở mục 4; `key` từng trường là `application_documents.field_key` với trường `file` |
| is_active | boolean | | app đặt true khi tạo |
| created_at, updated_at | timestamptz | | |
| deleted_at | timestamptz | ✓ | soft delete |

### service_assignments — cán bộ phụ trách dịch vụ (N-N)
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| staff_account_id | bigint | | PK, FK staff_accounts (RESTRICT) |
| service_type_id | bigint | | PK, FK service_types (RESTRICT) |
| created_at | timestamptz | | |

### application_statuses — trạng thái xử lý (bảng tra cứu)
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| code | varchar(30) | | PK |
| name | varchar(100) | | nhãn tiếng Việt |
| sort_order | bigint | | thứ tự hiển thị |
| is_final | boolean | | trạng thái kết thúc |

### applications — hồ sơ dịch vụ
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(30) | | UNIQUE, `HS-YYYYMMDD-000123` |
| citizen_id | bigint | | FK citizens (RESTRICT), người nộp |
| service_type_id | bigint | | FK service_types (RESTRICT) |
| department_id | bigint | | FK departments (RESTRICT), chốt lúc nộp |
| assignee_id | bigint | ✓ | FK staff_accounts (RESTRICT), người đang giữ hồ sơ |
| status | varchar(30) | | FK application_statuses, mặc định received |
| form_data | jsonb | | dữ liệu theo form_fields của dịch vụ: giá trị đã chuẩn hóa của các trường không phải file (tệp nằm ở `application_documents`) |
| form_fields | jsonb | | mặc định `[]`; bản chụp các trường đang bật của dịch vụ lúc nộp (migration 000010), để admin sửa form về sau không làm hồ sơ cũ mất nhãn / kiểu |
| result_note | text | ✓ | ghi chú kết quả |
| rejection_reason | text | ✓ | bắt buộc khi rejected (CHECK) |
| submitted_at | timestamptz | | |
| decided_at | timestamptz | ✓ | lúc approved / rejected |
| returned_at | timestamptz | ✓ | lúc trả kết quả; có giá trị = hồ sơ đã đóng |
| assignee_seen_at | timestamptz | ✓ | migration 000011; NULL = người đang giữ (`assignee_id`) chưa mở xem, dùng cho badge "hồ sơ mới" (D49). Nộp hồ sơ để NULL; nộp bổ sung và chuyển hồ sơ (phase 16) đặt lại NULL; migration điền `now()` cho hồ sơ đã giao từ trước |
| idempotency_key | uuid | ✓ | migration 000012; khóa chống nộp trùng do client gửi (header `Idempotency-Key`), NULL = không gửi. UNIQUE (citizen_id, idempotency_key) WHERE NOT NULL (D60) |
| created_at, updated_at | timestamptz | | |
| deleted_at | timestamptz | ✓ | soft delete |

### application_documents — tài liệu đính kèm
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| application_id | bigint | | FK applications (RESTRICT) |
| staff_account_id | bigint | ✓ | FK staff_accounts (RESTRICT). Null = công dân chủ hồ sơ tải lên. CHECK: `(kind = 'response') = (staff_account_id IS NOT NULL)` |
| kind | varchar(20) | | CHECK in (submission, supplement, response) |
| field_key | varchar(50) | ✓ | `key` của trường file trong form (migration 000010). Null = tài liệu bổ sung / phản hồi không gắn trường, hoặc hồ sơ tạo trước migration |
| file_name | varchar(255) | | tên gốc, chỉ để hiển thị |
| storage_path | varchar(500) | | đường dẫn lưu (tên UUID) |
| mime_type | varchar(100) | | pdf / jpeg / png — kiểm ở tầng ứng dụng (sniff nội dung file), không CHECK ở DB |
| size_bytes | bigint | | giới hạn kiểm ở tầng ứng dụng theo `MAX_UPLOAD_MB` (mặc định 10MB), không CHECK ở DB để đổi cấu hình không phải migrate |
| created_at | timestamptz | | |

### application_histories — lịch sử cập nhật hồ sơ
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| application_id | bigint | | FK applications (RESTRICT) |
| staff_account_id | bigint | ✓ | FK staff_accounts (RESTRICT), người thao tác. Null = công dân thao tác. CHECK: `(action IN ('submit','supplement')) = (staff_account_id IS NULL)` |
| recipient_id | bigint | ✓ | FK staff_accounts (RESTRICT), người nhận hồ sơ: người được forward, hoặc cán bộ được hệ thống tự giao lúc nộp. CHECK: forward → bắt buộc; submit → tùy chọn (null nếu chưa giao được ai); thao tác khác → null |
| action | varchar(30) | | CHECK in (submit, forward, request_supplement, supplement, approve, reject, return_result, upload_response) |
| from_status | varchar(30) | ✓ | FK application_statuses |
| to_status | varchar(30) | ✓ | FK application_statuses |
| note | text | ✓ | tin nhắn chuyển tiếp / nội dung cần bổ sung / lý do / ghi chú |
| created_at | timestamptz | | |

### notifications — thông báo cho công dân
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| citizen_id | bigint | | FK citizens (RESTRICT) |
| application_id | bigint | ✓ | FK applications (RESTRICT) |
| type | varchar(30) | | CHECK in (received, supplement_required, approved, rejected) |
| title | varchar(255) | | |
| body | text | | |
| read_at | timestamptz | ✓ | null = chưa đọc |
| emailed_at | timestamptz | ✓ | null = chưa / không gửi email; email kết quả (approved / rejected) gửi được thì cùng transaction ghi `returned_at` (D65). Chế độ `EMAIL_TRANSPORT=queue`: ghi khi API nhận `notification.emailed`, chỉ khi còn NULL (giữ mốc đầu; event trùng không đổi nó) (D68) |
| created_at | timestamptz | | |

### activity_logs — nhật ký hoạt động
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| actor_type | varchar(20) | ✓ | CHECK in (citizen, staff); null = hệ thống hoặc đăng nhập sai (chưa xác định được tài khoản) |
| actor_id | bigint | ✓ | id trong `citizens` hoặc `staff_accounts` theo `actor_type`; không FK |
| actor_name | varchar(255) | ✓ | tên tại thời điểm thao tác |
| action | varchar(50) | | dạng `entity.verb`; hiện có `auth.login`, `auth.login_failed`, `auth.logout`, `auth.token_reuse` (trình lại refresh token đã xoay quá 10 giây, D67), `auth.password_change`, `activity_log.purge`, `department.create`, `department.update`, `department.delete`, `staff.assign`, `staff.unassign`, `service_category.create` / `update` / `delete`, `service_type.create` / `update` / `delete`, `service.assign`, `service.unassign`, `citizen.register` (phase 19: công dân tự đăng ký; người thực hiện là công dân, mô tả che CCCD, D64), `citizen.create` / `update` / `lock` / `unlock` / `password_reset` / `delete`, `staff_account.create` / `update` / `lock` / `unlock` / `password_reset` / `delete`, `application.submit` (phase 12: entity `application`, người thực hiện là công dân, mô tả chỉ có mã hồ sơ + tên dịch vụ), `citizen.notification_settings` (phase 13: công dân đổi công tắc email thông báo; đánh dấu đã đọc không ghi log, D43), `application.supplement` (phase 14: công dân nộp bổ sung; mô tả không có ghi chú, D45), `application.delete` (phase 15: super admin xóa mềm hồ sơ đã trả kết quả; mô tả có mã hồ sơ, D50; mở xem / badge không ghi log, D49); `application.forward` / `request_supplement` / `reject` / `approve` / `return_result` / `upload_response` (phase 16: ghi sau commit; mô tả có mã hồ sơ, forward thêm tên người nhận, không có nội dung ghi chú, D54); `<entity>.export` / `.import` cho `citizen` / `staff_account` / `department` / `service_type` và `application.export` (phase 17 + 18: ghi một lần mỗi export, sau commit với import; mô tả có số dòng và bộ lọc, D57 / D59); các phase sau thêm vd `application.status_change` |
| entity_type | varchar(50) | ✓ | vd `application`, `citizen`, `staff_account`, `service_category`, `service_type` (cả `service.assign` / `unassign` ghi `service_type`); với hành động đăng nhập là chính tài khoản đăng nhập |
| entity_id | bigint | ✓ | |
| description | text | | mô tả dễ đọc; không chứa mật khẩu, token, số CCCD đầy đủ, chuỗi đăng nhập người dùng gõ |
| ip_address | varchar(45) | ✓ | IPv4 / IPv6 |
| created_at | timestamptz | | |

### refresh_tokens — refresh token xoay vòng (migration 000013)

Raw token chỉ nằm ở cookie `citizen_refresh` / `admin_refresh` của client; DB chỉ giữ sha256. Không có FK tới `citizens` / `staff_accounts` (tài khoản nằm ở hai bảng).

| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigserial | | PK |
| token_hash | bytea | | UNIQUE; sha256 của raw token |
| family_id | uuid | | chuỗi token sinh ra từ một lần đăng nhập; reuse thì thu hồi cả family (D67) |
| account_type | text | | CHECK in (citizen, staff) |
| account_id | bigint | | id trong `citizens` hoặc `staff_accounts` theo `account_type`; không FK |
| password_version | bigint | | `password_changed_at` (µs Unix, 0 = chưa đổi) lúc cấp; lệch mốc hiện tại của tài khoản thì không refresh được |
| created_at | timestamptz | | default now() |
| expires_at | timestamptz | | min(now + `REFRESH_TOKEN_TTL`, `family_expires_at`) |
| family_expires_at | timestamptz | | lúc đăng nhập + `REFRESH_FAMILY_MAX_AGE`; token con kế thừa nên chuỗi xoay không sống vô hạn |
| rotated_at | timestamptz | ✓ | có giá trị = token đã đổi sang token mới, dùng lại là reuse |
| replaced_by | bigint | ✓ | FK tự tham chiếu `refresh_tokens(id)` ON DELETE SET NULL; token kế nhiệm |
| revoked_at | timestamptz | ✓ | có giá trị = đã thu hồi (đăng xuất, reuse, đổi mật khẩu, khóa / mở khóa, xóa tài khoản) |
| created_ip | text | ✓ | IP lúc cấp |
| user_agent | text | ✓ | User-Agent lúc cấp |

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

### Xóa mềm và tham chiếu

`staff_accounts`, `citizens`, `service_types`, `service_categories`, `applications`, `departments` chỉ bị xóa mềm (GORM `Delete` = `UPDATE ... SET deleted_at`), nên DB không chạy `ON DELETE` nào. Mọi khóa ngoại trỏ tới 6 bảng này là `RESTRICT` (migration 000003): `DELETE` thô nhầm bị chặn thay vì âm thầm xóa / gỡ dữ liệu. Việc dọn tham chiếu là trách nhiệm của service, làm trong cùng transaction với thao tác xóa:

| Xóa mềm | Service phải làm | Phase |
|---|---|---|
| Cán bộ (`staff_accounts`) | Chặn 409 nếu còn giữ hồ sơ chưa đóng (`assignee_id`, `returned_at IS NULL`); bỏ trống `departments.leader_id`; xóa `service_assignments` của cán bộ; giữ `application_histories` / `application_documents` (kiểm toán); luôn còn ≥ 1 super admin active (D31); đặt `department_id = NULL` trong cùng transaction (cán bộ đã xóa mềm không còn tính vào phòng ban nào; từ phase 10) | 10 |
| Gỡ cán bộ khỏi phòng ban (không xóa tài khoản) | Chặn 409 nếu còn giữ hồ sơ chưa đóng; xóa `service_assignments` của cán bộ; nếu là trưởng phòng thì set `departments.leader_id = NULL` | 07 |
| Phòng ban (`departments`) | Chặn 409 nếu còn hồ sơ chưa trả kết quả (`applications.department_id`, `returned_at IS NULL`, gồm cả đã duyệt chưa trả và chưa giao); gỡ mọi cán bộ (`department_id = NULL`, xóa `service_assignments` của họ), **rồi** đếm lại: 409 (rollback việc gỡ) nếu các cán bộ vừa gỡ còn giữ hồ sơ chưa trả của phòng khác (hồ sơ được chuyển tới, D53; phase 16); `leader_id = NULL`; tắt (`is_active = false`, không xóa) dịch vụ của phòng; giữ hồ sơ, dịch vụ, lịch sử trỏ tới phòng đã xóa | 07 |
| Hồ sơ (`applications`) | Chỉ super admin, chỉ hồ sơ đã trả kết quả (`returned_at` có giá trị), khác → 409; khóa dòng hồ sơ `FOR UPDATE` rồi kiểm; giữ `application_documents`, `application_histories`, `notifications` (thông báo ẩn theo hồ sơ khỏi công dân, D50); ghi log `application.delete` | 15 |
| Công dân (`citizens`) | Chặn 409 nếu còn hồ sơ chưa trả kết quả (`applications.citizen_id`, `returned_at IS NULL`); giữ hồ sơ và thông báo (ẩn theo tài khoản) | 10 |
| Dịch vụ (`service_types`) | Chặn 409 nếu còn hồ sơ chưa trả kết quả (`applications.service_type_id`, `returned_at IS NULL`); xóa `service_assignments` của dịch vụ, ghi một log `service.unassign` cho mỗi cán bộ bị bỏ (D27) | 08 |
| Lĩnh vực (`service_categories`) | Chặn 409 nếu còn dịch vụ chưa xóa, kể cả đang tắt (`is_active = false`); dịch vụ đã xóa mềm vẫn trỏ tới lĩnh vực nên lĩnh vực không xóa cứng | 08 |
| Hồ sơ (`applications`) | Chỉ xóa hồ sơ đã trả kết quả; giữ tài liệu, lịch sử, thông báo (ẩn theo hồ sơ) và tệp trên ổ đĩa | 15 |

Truy vấn qua GORM tự loại bản đã xóa; truy vấn SQL viết tay phải thêm `deleted_at IS NULL`. Test `TestSchema_SoftDeleteLeavesReferencesForServiceToClean` khóa lại việc DB không tự dọn, mỗi phase xóa phải có test cho phần dọn của mình.

## 4. Dữ liệu cấu hình

**Seed `application_statuses`:**

| code | name | sort_order | is_final |
|---|---|---|---|
| received | Đã tiếp nhận (công dân cũng thấy "Đã tiếp nhận") | 1 | false |
| processing | Đang xử lý | 2 | false |
| supplement_required | Yêu cầu bổ sung | 3 | false |
| approved | Đã duyệt | 4 | true |
| rejected | Bị từ chối | 5 | true |

**Super admin đầu tiên:** seed từ biến môi trường `SUPER_ADMIN_EMAIL`, `SUPER_ADMIN_PASSWORD`. Hệ thống luôn phải còn ít nhất 1 super admin đang hoạt động; super admin không tự khóa / tự xóa.

**Luồng xử lý hồ sơ** (quy tắc kiểm ở tầng service, không lưu DB):

```text
Công dân nộp → [received] tự giao cho staff phụ trách (ít việc nhất; không có → trưởng phòng)
  Staff kiểm tra:
    ├─ tài liệu lỗi   → reject (bắt buộc lý do) → [rejected]
    ├─ thiếu giấy tờ  → yêu cầu bổ sung → [supplement_required] → công dân bổ sung → [processing]
    └─ hợp lệ         → forward → [processing] → phòng ban liên quan → forward → manager
  Manager đang giữ:  approve → [approved] | reject → [rejected]   (tự gửi thông báo + email)
                     → forward cho bộ phận cấp dưới → trả kết quả (returned_at, đóng hồ sơ)
```

| Thao tác | Ai được làm | Trạng thái hợp lệ | Kết quả |
|---|---|---|---|
| forward (người nhận + tin nhắn) | Người đang giữ; manager của phòng hồ sơ (`applications.department_id`); manager của phòng người đang giữ; super admin | mọi trạng thái, hồ sơ chưa đóng | đổi `assignee_id`, đặt lại `assignee_seen_at`; received → processing; tin nhắn ghi vào history, công dân không thấy |
| request_supplement (bắt buộc nội dung) | Người đang giữ | received, processing | supplement_required; thông báo công dân |
| supplement | Công dân chủ hồ sơ | supplement_required | processing; người giữ không đổi |
| reject (bắt buộc lý do) | Người đang giữ (staff khi tài liệu lỗi, hoặc manager); super admin | received, processing, supplement_required | rejected; thông báo + email |
| approve (ghi chú tùy chọn → `result_note`) | Manager đang giữ; super admin | received, processing | approved; thông báo + email |
| return_result | Người đang giữ (nút tay là dự phòng; thường hồ sơ đã tự trả, D65) | approved, rejected, chưa trả | ghi `returned_at`, đóng hồ sơ |
| upload_response | Người đang giữ | hồ sơ chưa quyết định (received / processing / supplement_required) | thêm tài liệu kind response; công dân thấy và tải được ngay khi tải lên |

Người nhận forward: tài khoản staff / manager đang hoạt động, đã thuộc một phòng ban chưa xóa (bất kỳ), không phải người gửi, không phải người đang giữ (sai → 422 `to_staff_account_id`). API `GET /api/admin/applications/forward-recipients` liệt kê các người này (trừ người gọi).

Bảng thao tác được hiện thực ở `backend/internal/workflow` (`Can`, `AllowedActions`; hàm thuần, phase 15 / 16 phải dùng lại, không tự viết lại luật). Kiểm **người thao tác trước, trạng thái sau**: sai người / phòng / vai trò → `ErrNotAllowed` (công dân nhận 404, cán bộ nhận 403), đúng người nhưng sai trạng thái → `ErrWrongState` (409). Hồ sơ đã trả kết quả (`returned_at` có giá trị) chặn mọi thao tác. Thứ tự khóa: khóa dòng hồ sơ (`FOR UPDATE`) trước, hỏi lại luật trên dòng đã khóa, rồi mới khóa cán bộ nhận (`FOR SHARE`, phase 16 forward); mỗi bước ghi dòng hồ sơ đúng một lần để Postgres không kiểm lại khóa ngoại và deadlock với xóa cán bộ (D52). Unique index idempotency (000012) chỉ làm hai request cùng (công dân, key) chờ nhau ở `INSERT`, không tạo vòng chờ với thứ tự khóa trên (D60).

**Hộp việc cán bộ và lịch sử chuyển** — không có bảng riêng, suy ra từ `application_histories` (D17):

| Tab | Điều kiện | Hiển thị thêm |
|---|---|---|
| Đang xử lý | `applications.assignee_id = tôi` | Nhận lúc = dòng history gần nhất có `recipient_id = tôi` |
| Đã xử lý (chỉ xem) | Tôi có ít nhất 1 dòng history là người thao tác, và tôi không còn giữ hồ sơ | Thao tác cuối của tôi (vd "Đã chuyển cho B lúc 10:30", "Đã trả kết quả") + người đang giữ hiện tại |

```sql
-- Tab "Đã xử lý" của cán bộ :me — mỗi hồ sơ kèm thao tác cuối của tôi
SELECT a.*, last.action, last.recipient_id, last.note, last.created_at AS my_last_action_at
FROM applications a
JOIN LATERAL (
  SELECT h.action, h.recipient_id, h.note, h.created_at
  FROM application_histories h
  WHERE h.application_id = a.id AND h.staff_account_id = :me
  ORDER BY h.created_at DESC
  LIMIT 1
) last ON true
WHERE a.assignee_id IS DISTINCT FROM :me
ORDER BY my_last_action_at DESC;
```

Timeline chi tiết hồ sơ (cả công dân lẫn cán bộ) đọc thẳng `application_histories` theo `created_at`: nộp → tự giao cho A → A chuyển B (tin nhắn) → B chuyển C → C duyệt → C chuyển D → D trả kết quả.

**Ví dụ `service_types.form_fields` và `applications.form_data`:**
```json
[
  {"key": "child_name", "label": "Họ tên trẻ", "type": "text", "required": true},
  {"key": "birth_date", "label": "Ngày sinh", "type": "date", "required": true},
  {"key": "gender", "label": "Giới tính", "type": "select", "required": true, "options": ["Nam", "Nữ"]}
]
```
```json
{"child_name": "Nguyễn Văn An", "birth_date": "2026-10-01", "gender": "Nam"}
```

**Định dạng `form_fields`** (kiểm bởi `backend/internal/formschema`, trả 422 theo ô dạng `form_fields[2].options`; phase 12 dùng lại để kiểm dữ liệu công dân nộp, xem D38):

| Thuộc tính | Bắt buộc | Mô tả |
|---|---|---|
| `key` | ✓ | snake_case, `^[a-z][a-z0-9_]{0,49}$`, duy nhất trong dịch vụ; là khóa trong `applications.form_data` và `application_documents.field_key` (varchar 50) |
| `label` | ✓ | nhãn hiển thị, ≤ 200 ký tự |
| `type` | ✓ | một trong 9 loại: `text`, `textarea`, `number`, `date`, `select`, `checkbox`, `email`, `phone`, `file` |
| `required` | ✓ | bắt buộc nhập |
| `active` | | `false` = ẩn khỏi form nộp mới nhưng giữ định nghĩa để bật lại; thiếu = `true`, lưu luôn có giá trị |
| `help` | | hướng dẫn, ≤ 500 ký tự; rỗng thì bỏ |
| `options` | chỉ `select` | 1–50 lựa chọn, mỗi lựa chọn ≤ 200 ký tự, không trùng (không phân biệt hoa thường) |
| `max_length` | chỉ `text`, `textarea` | 1–5000 |
| `min`, `max` | chỉ `number` | `min` ≤ `max` |
| `multiple` | chỉ `file` | cho nộp nhiều tệp |

Ràng buộc đặt sai loại → 422 đúng thuộc tính. Tối đa 20 trường (`MaxFields`). Thuộc tính lạ (vd. gõ nhầm `maxLength`) bị từ chối, không âm thầm bỏ qua. Nhãn, hướng dẫn, lựa chọn một dòng, không ký tự điều khiển. Tài liệu hồ sơ yêu cầu khai bằng trường `file`; `service_types.requirements` chỉ là ghi chú tự do.

## 5. Index

| Bảng | Index | Phục vụ |
|---|---|---|
| citizens | UNIQUE(citizen_id_number), UNIQUE(lower(email)), UNIQUE(phone), cùng WHERE deleted_at IS NULL; GIN trigram (`gin_trgm_ops`) trên `f_unaccent(full_name)`, `citizen_id_number`, `email`, `phone` WHERE deleted_at IS NULL (`idx_citizens_search_*`) | đăng nhập công dân; mỗi người một CCCD, một email, một SĐT; tìm `q` ở trang quản trị (D35) |
| staff_accounts | UNIQUE(lower(email)) WHERE deleted_at IS NULL; (role); (department_id); GIN trigram trên `f_unaccent(full_name)`, `email` WHERE deleted_at IS NULL (`idx_staff_accounts_search_*`) | đăng nhập cán bộ, lọc role, cán bộ theo phòng ban; tìm `q` ở trang quản trị (D35) |
| departments | UNIQUE(lower(code)) WHERE deleted_at IS NULL (`idx_departments_code_active`); UNIQUE(leader_id) WHERE deleted_at IS NULL (`idx_departments_leader_id_active`) | mã phòng ban không trùng kể cả khác hoa thường, tạo lại được mã phòng đã xóa; mỗi manager làm trưởng tối đa 1 phòng chưa xóa |
| service_categories | UNIQUE(lower(code)) WHERE deleted_at IS NULL (`idx_service_categories_code_active`) | mã lĩnh vực không trùng kể cả khác hoa thường, tạo lại được mã lĩnh vực đã xóa |
| service_types | UNIQUE(lower(code)) WHERE deleted_at IS NULL; (category_id); (department_id) | catalog lọc theo lĩnh vực. Tìm theo mã / tên (`unaccent(...) ILIKE`) quét tuần tự, chưa có index vì bảng nhỏ (D30) |
| service_assignments | (service_type_id) | tìm cán bộ phụ trách khi tự giao |
| applications | (citizen_id, submitted_at DESC); (assignee_id, status); (department_id, status); (service_type_id); `idx_applications_assignee_unseen` (assignee_id) WHERE assignee_seen_at IS NULL AND returned_at IS NULL AND deleted_at IS NULL (migration 000011); UNIQUE `idx_applications_citizen_idempotency` (citizen_id, idempotency_key) WHERE idempotency_key IS NOT NULL (migration 000012) | "hồ sơ của tôi", scope Staff/Manager, chặn xóa dịch vụ; đếm badge "hồ sơ mới" (index nhỏ vì chỉ hồ sơ chưa xem, chưa trả, chưa xóa) |
| application_documents | (application_id) | tài liệu của một hồ sơ |
| application_histories | (application_id, created_at); (staff_account_id); (recipient_id) | timeline chi tiết; tab "Đã xử lý"; mốc "nhận lúc" |
| notifications | (citizen_id, created_at DESC); (citizen_id) WHERE read_at IS NULL | danh sách + đếm chưa đọc |
| activity_logs | (created_at); (action); (actor_type, actor_id) | lọc log, xóa log cũ |
| refresh_tokens | UNIQUE(token_hash); `ix_refresh_tokens_family` (family_id); `ix_refresh_tokens_account` (account_type, account_id), không partial | tra token khi refresh; thu hồi cả family khi reuse; thu hồi / dọn mọi phiên của một tài khoản |
| outbox_events | `ix_outbox_events_due` (next_attempt_at, created_at) WHERE published_at IS NULL; `ix_outbox_events_unpublished_created` (created_at) WHERE published_at IS NULL; `ix_outbox_events_published` (published_at) WHERE published_at IS NOT NULL | relay lấy row tới hạn; đo `outbox_lag_seconds` (min `created_at` đọc đầu index) kể cả khi hàng đợi phình lúc RabbitMQ tắt; janitor xóa row cũ |
| chat_threads | UNIQUE(application_id) WHERE application_id IS NOT NULL (`uq_chat_threads_application`); UNIQUE(direct_key) WHERE direct_key IS NOT NULL (`uq_chat_threads_direct`) | một thread mỗi hồ sơ / mỗi cặp cán bộ, mở đồng thời không tạo trùng |
| chat_participants | PK (thread_id, staff_account_id); `ix_chat_participants_staff` (staff_account_id) | tra thread của tôi, đếm chưa đọc |
| chat_messages | `ix_chat_messages_thread` (thread_id, id) | phân trang keyset theo `before_id`, đếm tin chưa đọc (id > last_read_message_id) |

## 6. Quyết định thiết kế

| # | Quyết định | Lý do | Phương án đã cân nhắc |
|---|---|---|---|
| D1 | Tách 2 bảng tài khoản: `citizens` và `staff_accounts` | Tài khoản cán bộ là tài khoản công việc do cơ quan cấp/thu hồi; một người có thể vừa là công dân vừa là cán bộ mà không đụng nhau; đăng nhập và vòng đời khác nhau | Một bảng `users` + `role` → người vừa là cán bộ vừa là công dân phải có 2 dòng trong cùng bảng, khóa tài khoản công việc dễ ảnh hưởng tài khoản cá nhân |
| D2 | Thông tin cá nhân công dân nằm luôn trong `citizens` | Bảng đã chỉ dành cho công dân, không cần tách 1-1 | Bảng `citizen_profiles` riêng → thêm join không cần thiết |
| D3 | Token mang loại tài khoản (`typ=citizen` / `typ=staff`) | Hai bảng đánh id riêng nên công dân #5 và cán bộ #5 cùng tồn tại; middleware từng nhóm API chỉ nhận đúng `typ` | Chỉ dựa vào id → công dân có thể thao tác dưới danh nghĩa cán bộ cùng id |
| D4 | Người thao tác trên tài liệu / lịch sử: một cột `staff_account_id` cho phép null (null = công dân chủ hồ sơ) + CHECK theo `kind` / `action` | Công dân thao tác luôn là chủ hồ sơ (`applications.citizen_id`), không cần lưu lại | 2 cột FK `citizen_id` + `staff_account_id` → thừa và phải CHECK "đúng 1 cột có giá trị" |
| D5 | `activity_logs` lưu `actor_type` + `actor_id` + `actor_name`, không FK | Log là dữ liệu kiểm toán: ghi cho cả 2 loại tài khoản, vẫn đọc được khi tài khoản bị xóa | FK tới từng bảng → chặn xóa tài khoản, phải tách 2 cột |
| D6 | Bắt đổi mật khẩu lần đầu khi mật khẩu do admin cấp | Nếu super admin biết mật khẩu, log "cán bộ A duyệt hồ sơ" không chứng minh được A làm | Chỉ super admin cấp và reset |
| D7 | Cán bộ thuộc 1 phòng ban: `staff_accounts.department_id` | Đủ cho "thêm/xóa cán bộ khỏi phòng ban"; scope Manager chỉ so sánh 1 cột | Bảng N-N → phức tạp hơn mà requirement không cần |
| D8 | `applications.department_id` chốt lúc nộp | Dịch vụ đổi phòng ban sau này không làm lệch hồ sơ cũ; lọc theo Manager không cần join | Join qua `service_types` mỗi lần truy vấn |
| D9 | Thông tin theo dịch vụ lưu JSONB | Mỗi dịch vụ một bộ field, không phải tạo bảng theo dịch vụ | Mô hình EAV (bảng field + bảng value) → truy vấn và validate phức tạp |
| D10 | Trạng thái là bảng tra cứu, luật chuyển trạng thái nằm trong code | Có nhãn tiếng Việt + FK đảm bảo giá trị hợp lệ; luật theo role dễ test | Bảng transitions trong DB → thừa cho 5 trạng thái |
| D11 | Mã hồ sơ lấy từ sequence | Không trùng khi nhiều người nộp cùng lúc | `MAX(id)+1` → dễ trùng khi đồng thời |
| D12 | Soft delete cho citizens, staff_accounts, service_types, applications, departments; unique chỉ tính bản chưa xóa; tham chiếu do service dọn (mục "Xóa mềm và tham chiếu") | Giữ toàn vẹn hồ sơ, lịch sử, log | Xóa cứng → mất dữ liệu tham chiếu |
| D13 | `departments.leader_id` FK tới tài khoản manager | Trưởng phòng là cán bộ có tài khoản (mentor xác nhận); dùng làm người nhận dự phòng khi tự giao hồ sơ. FK vòng departments ↔ staff_accounts nên khóa ngoại này thêm bằng `ALTER TABLE` sau khi tạo bảng cán bộ (migration 000001) | Lưu tên dạng text → không liên kết được với tài khoản |
| D14 | Một thao tác forward duy nhất để chuyển hồ sơ (thay cho reassign) | Quy trình thực tế là chuyền tay: staff → phòng ban liên quan → manager → bộ phận trả kết quả; chỉ cần người nhận + tin nhắn | Nhiều API riêng cho từng kiểu chuyển (lên cấp trên, sang phòng ban khác, giao lại) |
| D15 | Trả kết quả là cột `returned_at`, không thêm trạng thái | Công dân vẫn thấy đúng trạng thái requirement (đã duyệt / bị từ chối); đóng hồ sơ là thông tin nội bộ | Thêm trạng thái "completed" → che mất kết quả duyệt / từ chối |
| D16 | Thông báo + email kết quả gửi tự động ngay khi duyệt / từ chối | Trạng thái và thông báo luôn khớp; bộ phận cấp dưới chỉ lo hồ sơ giấy | Gửi khi trả kết quả → công dân thấy trạng thái trước khi nhận thông báo |
| D17 | Trạng thái của từng cán bộ trên hồ sơ (đang giữ / đã chuyển / đã xử lý) suy ra từ `application_histories`, không thêm bảng | Lịch sử đã có đủ người thao tác, người nhận, tin nhắn, thời điểm; ít bảng, ít chỗ phải giữ đồng bộ | Bảng `application_assignments` (1 dòng / lượt giữ hồ sơ, có status, nhận lúc, kết thúc lúc) → truy vấn hộp việc đơn giản hơn nhưng thêm 1 nơi phải cập nhật cùng transaction |
| D18 | Schema quản lý bằng migration SQL có version (golang-migrate), file `NNNNNN_ten.up.sql` / `.down.sql` nhúng vào binary, chạy khi khởi động | Mỗi thay đổi schema có lịch sử, review được, rollback được; đổi định nghĩa ràng buộc (vd. thêm giá trị enum vào CHECK) bằng migration mới thay vì phụ thuộc tên. Test so giá trị CHECK với hằng enum Go và so cột với struct GORM để không lệch | GORM AutoMigrate + ràng buộc tạo `IF NOT EXISTS` theo tên → đổi định nghĩa không bao giờ được áp dụng, test chỉ so tên nên vẫn xanh (mentor review PR #20); gormigrate → vẫn phải viết SQL cho CHECK / partial index |
| D19 | Email cán bộ và mã phòng ban / lĩnh vực / dịch vụ unique theo `lower(...)` | `Admin@x.vn` và `admin@x.vn` là một người; mã nhập tay hoặc import CSV dễ lệch hoa thường. DB chặn luôn, không chỉ dựa vào code chuẩn hóa | Chỉ `ToLower` ở tầng ứng dụng → đường ghi nào quên chuẩn hóa là tạo được bản trùng (mentor review PR #20); kiểu `citext` → thêm extension, so sánh ngầm khó thấy khi đọc truy vấn |
| D20 | Khóa ngoại trỏ tới bảng xóa mềm là `RESTRICT`; service dọn tham chiếu trong transaction khi xóa | Xóa mềm không kích hoạt `ON DELETE`, nên `CASCADE` / `SET NULL` chỉ tạo cảm giác an toàn giả; dọn ở service thì trả được 409 rõ ràng và test được theo từng chức năng | `CASCADE` / `SET NULL` (bản đầu, mentor review PR #20: cán bộ đã xóa vẫn là người giữ hồ sơ, trưởng phòng, còn phân công); trigger khi `deleted_at` đổi → logic ẩn trong DB, khó trả lỗi nghiệp vụ |
| D21 | Mỗi công dân một CCCD, một email, một SĐT bắt buộc (migration 000004); đăng ký kiểm trùng cả ba trước khi băm mật khẩu, trùng thì trả 409 kèm `fields` chỉ ô trùng và không ghi gì | Thông báo, email luôn đến đúng một tài khoản và luôn có số để liên lạc; người dùng biết ngay ô nào cần sửa. Unique index là lớp chặn cuối khi hai người đăng ký cùng lúc | Email không unique để người nhà dùng chung, SĐT không bắt buộc (bản đầu) → một email gắn nhiều tài khoản, không xác định được email thuộc ai; chỉ dựa vào unique index → băm mật khẩu và chạy `INSERT` rồi mới biết trùng, chỉ báo được trùng chung chung |
| D22 | Đổi mật khẩu thu hồi mọi token đã cấp trước đó (cả token đang dùng, cả máy khác): cột `password_changed_at` (migration 000005); token ghi mốc đổi mật khẩu đọc cùng lúc với hash đã kiểm (claim `pwv`, micro giây, 0 = chưa đổi), middleware so **bằng** mốc hiện tại; API đổi mật khẩu trả token mới; ghi mật khẩu mới kèm điều kiện hash cũ (hai lần đổi song song thì một lần nhận 401, không ghi đè nhau) | Đổi mật khẩu vì nghi lộ thì phiên cũ phải mất hiệu lực ngay; middleware vốn đọc tài khoản mỗi request nên kiểm thêm không tốn query; so bằng nhau thì token ký sau lần đổi nhưng theo mật khẩu cũ (đăng nhập đọc hash cũ, bcrypt ~50ms, lần đổi xen vào rồi mới ký) vẫn bị thu hồi | So `iat` với `password_changed_at` (bản đầu, kể cả tới mili giây) → kẻ biết mật khẩu cũ đăng nhập liên tục thì lượt đăng nhập vắt qua lúc đổi giữ được token 7 ngày (review PR #24); cột `token_version` riêng → cùng tác dụng nhưng thêm cột trong khi `password_changed_at` đã đủ làm phiên bản; chỉ blacklist jti → không biết hết các token đã cấp cho tài khoản |
| D23 | Đăng nhập sai (`auth.login_failed`) ghi với `actor_type` / `actor_id` NULL và không lưu chuỗi đăng nhập thô; xóa log cũ chỉ cho ngày cách hôm nay ≥ 30 ngày (theo ngày Việt Nam), xóa các dòng trước 00:00 UTC+7 và ghi log `activity_log.purge` trong cùng transaction; ngày lọc / xóa hiểu theo múi giờ cố định UTC+7 | Chuỗi đăng nhập thô có thể là mật khẩu gõ nhầm vào ô tên đăng nhập, còn kẻ dò tài khoản thì chưa có tài khoản để gắn; giữ tối thiểu 30 ngày để không xóa nhầm log vừa phát sinh; ghi cùng transaction thì không có lần xóa nào mà thiếu dấu vết kiểm toán; Việt Nam không có giờ mùa hè nên UTC+7 cố định, kết quả không phụ thuộc múi giờ server | Ghi tên đăng nhập người dùng gõ → có thể lộ mật khẩu trong log; cho xóa theo mọi ngày → xóa được cả dấu vết vừa gây ra; ghi log xóa sau khi xóa xong (hai bước) → crash giữa chừng mất dấu vết; dùng múi giờ server → cùng một ngày lọc ra kết quả khác nhau giữa các máy |
| D24 | Phòng ban xóa mềm (migration 000006): `deleted_at`, unique `code` / `leader_id` thành partial index `WHERE deleted_at IS NULL`. Xóa bị 409 khi còn hồ sơ chưa trả kết quả; ngược lại cùng transaction gỡ mọi cán bộ (xóa phân công dịch vụ), bỏ trưởng phòng, tắt dịch vụ của phòng rồi xóa mềm; ghi log `department.delete` sau commit kèm một `staff.unassign` cho mỗi cán bộ bị gỡ | Hồ sơ, dịch vụ, lịch sử vẫn trỏ tới phòng (FK RESTRICT) nên không xóa cứng; mã và trưởng phòng của phòng đã xóa phải dùng lại được; hồ sơ chưa trả kết quả mà mất phòng thì không còn ai xử lý; tắt (không xóa) dịch vụ để không nhận hồ sơ mới mà vẫn giữ dữ liệu cũ | Chặn xóa khi còn cán bộ / dịch vụ (BR8 bản đầu) → super admin phải gỡ từng người; xóa khi còn hồ sơ đang mở → hồ sơ mồ côi; unique toàn bảng → mã / trưởng phòng của phòng đã xóa bị giữ mãi |
| D25 | Cán bộ thuộc tối đa 1 phòng; thêm người từ phòng khác = chuyển trong 1 transaction, 409 nếu còn giữ hồ sơ chưa trả kết quả hoặc đang là trưởng phòng cũ; phân công dịch vụ cũ bị xóa. Gỡ thành viên: 409 nếu còn giữ hồ sơ chưa trả, là trưởng phòng thì `leader_id = NULL`. Trưởng phòng phải là manager chưa xóa (422), 409 nếu đang lãnh đạo phòng khác; manager phòng khác được chuyển sang; `leader_id = null` chỉ bỏ trưởng phòng, vẫn là thành viên. Khóa luôn theo thứ tự phòng ban rồi cán bộ (`SELECT ... FOR UPDATE`) | Hồ sơ đang giữ và phân công dịch vụ gắn với phòng cũ; chuyển ngầm sẽ để lại hồ sơ / phân công mồ côi. Thứ tự khóa cố định tránh deadlock khi hai thao tác chạm cùng phòng và cùng cán bộ | Cho chuyển phòng kèm hồ sơ → phải chọn người nhận thay; tự gỡ trưởng phòng cũ khi chuyển → mất trưởng phòng mà không ai hay |
| D26 | Sửa phòng ban dùng khóa lạc quan: `updated_at` trong `DepartmentResponse` phải gửi lại ở `PUT` (thiếu → 422 ô `updated_at`; khác bản đang lưu → 409); mọi body JSON sai UTF-8 → 400, ký tự NUL trong ô văn bản → 422 ô đó | `PUT` thay toàn bộ (kể cả trưởng phòng), hai super admin sửa song song sẽ ghi đè nhau mà không biết; `encoding/json` âm thầm đổi byte lỗi thành U+FFFD, PostgreSQL từ chối NUL | Last-write-wins (bản đầu) → mất thay đổi của người kia; ETag / `If-Match` → thêm header, frontend vẫn phải đọc `updated_at` để hiển thị |
| D27 | Lĩnh vực xóa mềm (migration 000007: `deleted_at`, `sort_order`, `description`; unique `code` thành partial index). Xóa lĩnh vực 409 khi còn dịch vụ chưa xóa (kể cả tắt). Xóa dịch vụ 409 khi còn hồ sơ chưa trả kết quả (`returned_at IS NULL`), không chỉ 3 trạng thái đang xử lý; muốn ngừng nhận hồ sơ mới thì tắt dịch vụ | Dịch vụ đã xóa mềm vẫn trỏ tới lĩnh vực (FK RESTRICT) nên không xóa cứng; hồ sơ đã duyệt nhưng chưa trả kết quả vẫn cần dịch vụ để hiển thị và xử lý; mã lĩnh vực đã xóa phải dùng lại được | Xóa cứng lĩnh vực → vướng FK từ dịch vụ đã xóa; chặn xóa dịch vụ theo trạng thái → bỏ sót hồ sơ đã duyệt chưa trả; tự chuyển / xóa dịch vụ khi xóa lĩnh vực → mất dữ liệu ngoài ý muốn |
| D28 | Cán bộ phụ trách dịch vụ phải là staff / manager đang hoạt động, thuộc đúng phòng tiếp nhận (422 ô `staff_account_id`); manager chỉ xem / gán dịch vụ phòng mình (dịch vụ phòng khác → 404). Xóa dịch vụ hoặc đổi phòng của dịch vụ: cùng transaction xóa hết `service_assignments`, ghi một `service.unassign` cho mỗi người. Hồ sơ đã nộp giữ phòng ban lúc nộp (D8) nên phòng cũ xử lý tiếp. Dịch vụ của phòng đã xóa: xóa được, sửa phải chuyển sang phòng còn hoạt động (422 `department_id`) | Phân công chỉ có nghĩa trong phòng tiếp nhận; giữ phụ trách cũ sau khi đổi phòng là gán cho người ngoài phòng; một log mỗi người để tra lịch sử phụ trách từng dịch vụ | Giữ phụ trách khi đổi phòng → người ngoài phòng nhận hồ sơ tự giao; chỉ ghi một log tổng → không biết ai bị bỏ; cho sửa dịch vụ của phòng đã xóa → bật lại dịch vụ của phòng không còn tồn tại |
| D29 | Thứ tự khóa khi ghi dịch vụ: lĩnh vực / phòng ban (`FOR SHARE`) → cán bộ (`FOR UPDATE`) → dịch vụ (`FOR UPDATE`). Sửa / xóa dịch vụ đọc dịch vụ trước để biết phòng hiện tại, khóa chia sẻ phòng đó rồi mới khóa dòng dịch vụ và kiểm lại phòng chưa đổi (đổi → 409). Xóa lĩnh vực khóa `FOR UPDATE` dòng lĩnh vực, còn thêm / chuyển dịch vụ giữ `FOR SHARE` | Xóa phòng ban khóa phòng ban rồi mới tới dịch vụ; khóa dịch vụ trước phòng ban ở đường khác gây deadlock (`40P01`, 500) tìm ra ở review; khóa chia sẻ trên lĩnh vực / phòng ban chặn xóa chúng giữa lúc kiểm và lúc ghi mà các thao tác dịch vụ không chặn nhau | Khóa dịch vụ trước phòng ban → deadlock với xóa phòng ban; không khóa tham chiếu → dịch vụ trỏ tới lĩnh vực / phòng vừa bị xóa; khóa `FOR UPDATE` cả lĩnh vực / phòng ban → mọi thao tác dịch vụ cùng phòng xếp hàng |
| D30 | Danh mục công khai (`GET /api/service-categories`, `/api/services`, `/api/services/:id`, không cần đăng nhập) chỉ thấy dịch vụ bật và chưa xóa; chỉ liệt kê lĩnh vực chưa xóa có ít nhất một dịch vụ như vậy; dịch vụ tắt / đã xóa trả 404. Tìm `q` theo mã / tên dùng `unaccent(col) ILIKE unaccent(pattern)` (extension `unaccent`, migration 000008) nên "dang ky" khớp "Đăng ký"; áp cả cho tìm ở trang admin | Công dân không được thấy dịch vụ đã ngừng nhận hồ sơ, và bấm vào lĩnh vực không được ra danh sách rỗng; người Việt hay gõ không dấu. `unaccent` là extension contrib, trusted từ PostgreSQL 13 nên chủ database tạo được, không cần superuser, nhưng user DB khi deploy phải có quyền `CREATE` trên database; bảng dịch vụ nhỏ nên chưa cần index | Cột `name_unaccented` lưu sẵn → thêm cột phải giữ đồng bộ ở mọi đường ghi; chuẩn hóa dấu ở tầng Go → không dùng được trong `ILIKE` / phân trang ở DB; `pg_trgm` + index GIN → thêm extension và index mà dữ liệu chưa đáng; lọc `is_active` ở frontend → lộ dịch vụ đã tắt qua API |
| D31 | Luôn còn ≥ 1 super admin hoạt động: khóa, xóa, hạ vai trò super admin cuối cùng → 409; không tự khóa / cấp lại mật khẩu / xóa / đổi vai trò của chính mình (422). Thao tác nhắm một super admin khóa `FOR UPDATE` cả nhóm super admin đang hoạt động (theo thứ tự id) rồi mới khóa dòng cán bộ đích; thứ tự khóa chung: phòng ban → nhóm super admin → cán bộ. Super admin không thuộc phòng ban (422 nếu gửi `department_id`); staff / manager bắt buộc có phòng ban | Đếm rồi mới ghi thì hai request song song khóa hai super admin cuối đều thấy "còn người kia" và cùng thành công; khóa cả nhóm làm các request này chạy tuần tự, request sau thấy nhóm đã đổi. Thứ tự khớp phòng ban → cán bộ của D25 nên không deadlock | Đếm không khóa → race để hệ thống không còn super admin; khóa bảng / advisory lock → thô hơn mà không cần; chỉ chặn ở frontend → API vẫn gọi trực tiếp được |
| D32 | Super admin cấp lại mật khẩu (`PATCH .../password`, mật khẩu do admin nhập) → `must_change_password = true` và đặt `password_changed_at` = giờ hiện tại (cắt về micro giây): mọi token cũ hết hiệu lực theo cơ chế D22, kể cả phiên đang mở. Mật khẩu không vào log (`citizen.password_reset` / `staff_account.password_reset`). Công dân do admin tạo hộ cũng bị bắt đổi mật khẩu ở lần đăng nhập đầu. Không tự cấp lại cho chính mình (422 ô `id`, review PR #29): tự đổi qua `PUT /api/admin/me/password` có kiểm mật khẩu hiện tại | Reset vì nghi lộ tài khoản thì phiên cũ phải mất ngay; dùng lại D22 nên không thêm cột / cơ chế; admin biết mật khẩu nên phải bắt đổi (xem BR3) | Reset chỉ đổi hash → kẻ giữ token vẫn dùng tới khi hết hạn; sinh mật khẩu ngẫu nhiên và gửi email → chưa có kênh gửi, vẫn phải hiển thị cho admin |
| D33 | Email cán bộ không sửa được sau khi tạo (`PUT /api/admin/staff-accounts/:id` không nhận email), CCCD công dân cũng vậy (BR1). Cần đổi email thì tạo tài khoản mới | Email là tên đăng nhập và là định danh trong log kiểm toán (D5); đổi được thì "cán bộ A" đổi nghĩa sau lần sửa, và cần quy trình xác thực email mới | Cho sửa email → phải kiểm trùng `lower(email)` (D19) mỗi lần sửa, log cũ mất liên kết với tên đăng nhập |
| D34 | Hai mã 409 khác nhau: `stale_update` khi khóa lạc quan thất bại (`updated_at` gửi lên khác bản đang lưu, hoặc đối tượng vừa bị đổi trong lúc xử lý) và `conflict` khi vi phạm luật nghiệp vụ (còn hồ sơ chưa trả, super admin cuối, trùng dữ liệu). Áp cho mọi `PUT` có `updated_at` (phòng ban, lĩnh vực, dịch vụ, công dân, cán bộ). Thêm: `account_locked` (403) cho tài khoản bị khóa, 499 (log INFO, không body) khi client hủy request trước khi server trả lời | Client xử lý khác nhau: `stale_update` → tải lại bản mới rồi sửa lại; `conflict` → giữ chỉnh sửa và đọc message để xử lý; `account_locked` → đăng xuất và báo lý do. Client hủy (đóng tab, đổi trang) không phải sự cố, không nên báo 500 / ERROR trong log | Một mã `conflict` cho tất cả → frontend phải đoán theo message; ghi 500 khi `context.Canceled` → log tràn lỗi giả (chỉ coi là 499 khi context của request đã hủy thật) |
| D35 | Tìm tài khoản ở trang quản trị (`q`: họ tên không dấu, CCCD, email, SĐT) dùng index GIN trigram (`pg_trgm`, migration 000009), partial `WHERE deleted_at IS NULL`. `unaccent()` chỉ STABLE nên không đánh index được: hàm `f_unaccent(text)` gắn cố định từ điển `public.unaccent`, khai IMMUTABLE; query phải gọi `f_unaccent(cột) ILIKE f_unaccent(mẫu)` thì planner mới dùng index | Mẫu `'%...%'` không dùng được B-tree nên mỗi lần tìm quét cả bảng, hai lần (đếm + trang); bảng `citizens` lớn dần theo số người dân. Đo trên 50k công dân: BitmapOr qua 4 index ~3 ms, quét tuần tự ~55 ms. `pg_trgm` trusted từ PG13 như `unaccent` (D30) | Giữ quét tuần tự như dịch vụ (D30) → chậm dần theo số công dân; cột `full_name_unaccented` lưu sẵn → phải đồng bộ ở mọi đường ghi; full-text search (`tsvector`) → không khớp chuỗi con của CCCD / SĐT |
| D36 | `updated_at` của `citizens` / `staff_accounts` là phiên bản phần hồ sơ mà `PUT` của super admin sửa (khóa lạc quan, D26): khóa, mở khóa, cấp lại / tự đổi mật khẩu, ghi `last_login_at` dùng `UpdateColumn(s)` nên không đổi nó; đổi phòng ban (có trong form cán bộ) vẫn đổi. Mở khóa đặt `password_changed_at` = giờ hiện tại: mọi token cấp trước đó (kể cả token kẻ gian giữ lúc tài khoản bị khóa) hết hiệu lực theo D22, người dùng phải đăng nhập lại; lúc đang khóa vẫn trả 403 `account_locked` | Trước đây các thao tác này đổi `updated_at`: form đang mở bị 409 giả (người kia chỉ vừa đăng nhập), còn form lấy lại `updated_at` mới sau khi khóa thì ghi đè âm thầm thay đổi của admin khác. Khóa vì nghi lộ tài khoản mà mở khóa vẫn dùng lại được token cũ (sống 7 ngày) thì khóa vô nghĩa | Thu hồi lúc khóa → middleware kiểm thu hồi trước trạng thái nên trả 401 thay vì `account_locked`, mất thông báo bị khóa; chỉ ghi docs → phải nhớ khóa kèm cấp lại mật khẩu; cột `version` riêng → thêm cột trong khi `updated_at` đủ dùng nếu chỉ sửa hồ sơ mới đổi |
| D37 | Công dân tự sửa hồ sơ (`PUT /api/me/profile`) thay toàn bộ 7 trường hồ sơ, bắt buộc gửi lại `updated_at` (khóa lạc quan như D26/D34: thiếu → 422, cũ → 409 `stale_update`), dùng chung validator với đăng ký và admin sửa; CCCD không đổi (khác bản lưu → 422); SĐT / email đã thuộc tài khoản khác → 409 `conflict` theo ô. Ghi `citizen.update` với actor là chính công dân, mô tả chỉ có họ tên và CCCD đã che | Cùng luật với admin sửa công dân (D33, D36) nên hai nơi sửa không ghi đè âm thầm lên nhau; log theo actor để tra được ai tự sửa | Tách validator riêng cho trang cá nhân → hai nơi dễ lệch luật; bỏ `updated_at` → ghi đè thay đổi của admin |
| D38 | Nộp hồ sơ (`POST /api/applications`, multipart: `service_type_id`, `form_data` JSON, `service_version` tùy chọn, tệp `file_1`..`file_10`) kiểm theo các trường **đang bật** của dịch vụ; giá trị và tệp của trường đã tắt bị bỏ qua (form đổi trong lúc công dân điền). `form_data` ánh xạ trường file → tên ô (`"file_1"` hoặc mảng nếu `multiple`). Checkbox `required` phải là `true`, checkbox không gửi lưu `false`; text / textarea mặc định tối đa 255 / 2000 ký tự khi không có `max_length`, chặn ký tự điều khiển và ký tự đảo hướng chữ; SĐT chuẩn hóa như tài khoản. `form_data` ≤ 1MB (quá → 413, chặn trước khi đọc JSON); nhiều key hơn `max(số trường, 20)` → một lỗi `form_data`. 422 theo key trường, `form_data`, `service_type_id`, `service_version`, `file_N`, `files`. `form_data` lưu giá trị đã chuẩn hóa của trường không phải file; tệp lưu ở `application_documents` kèm `field_key`. Cho nộp nhiều hồ sơ cùng dịch vụ kể cả khi hồ sơ trước chưa trả | Swagger 2.0 không khai báo được tên phần động nên dùng 10 ô cố định; dùng chung `formschema` với admin nên hai phía không lệch luật; hồ sơ cũ không chặn hồ sơ mới theo yêu cầu người dùng | Tên phần = `key` (Swagger không mô tả được, key có thể trùng `form_data`); chặn nộp trùng dịch vụ → công dân không nộp lại được khi hồ sơ cũ bị treo |
| D39 | `service_version` = `updated_at` của `GET /api/services/:id` lúc tải form (nay có trả `updated_at`); khác bản đang lưu → 409 `stale_update`, trang nộp tải lại form. Bỏ trống thì không kiểm. `applications.form_fields` chụp các trường đang bật lúc nộp (migration 000010) | Admin sửa form giữa lúc công dân điền không để dữ liệu nộp lệch với form đã hiển thị; bản chụp giữ nhãn / kiểu cho hồ sơ cũ | Không kiểm phiên bản → hồ sơ nộp theo form đã bị sửa; chỉ tham chiếu `service_types.form_fields` hiện tại → hồ sơ cũ mất nhãn khi admin đổi form |
| D40 | Tệp: pdf / jpg / png (sniff nội dung), ≤ `MAX_UPLOAD_MB` / tệp (quá → 413), ≤ 10 tệp / hồ sơ (`dto.MaxApplicationFiles`: một hằng cho cả giới hạn body và tên ô `file_N`), tên gốc làm sạch (UTF-8 hợp lệ, bỏ ký tự điều khiển, ≤ 255 ký tự). Ô tệp không trường nào dùng, một tệp dùng cho 2 trường, trường trỏ tới ô không gửi → 422. API cần `STORAGE_DIR` để lưu tệp; lỗi sau khi lưu tệp thì xóa tệp đã lưu. Route nâng giới hạn body lên 10 tệp × `MAX_UPLOAD_MB` + 1MB | Tin MIME khai báo là không an toàn; không để tệp mồ côi trên ổ đĩa | Tin `Content-Type` của client; tên gốc đưa thẳng vào DB → ký tự lạ gây 500 |
| D41 | Mã hồ sơ `HS-YYYYMMDD-NNNNNN`: ngày theo giờ Việt Nam, số từ sequence `application_code_seq`. Tự giao: cán bộ phụ trách dịch vụ (`service_assignments`) đang hoạt động, chưa xóa, cùng phòng, ít hồ sơ chưa trả kết quả nhất (hòa → id nhỏ hơn); không có → trưởng phòng đang hoạt động; không có → `assignee_id` NULL. Hai người nộp cùng lúc có thể cùng chọn một cán bộ (cân tải gần đúng, chấp nhận) | Sequence không trùng khi nộp đồng thời (D11); hồ sơ không bị bỏ rơi khi dịch vụ chưa có người phụ trách | Đếm hồ sơ rồi khóa cán bộ để cân tải chính xác → mọi lần nộp xếp hàng; để NULL ngay khi chưa có người phụ trách → hồ sơ không ai thấy |
| D42 | Một transaction tạo hồ sơ + tài liệu (`field_key`) + dòng history `submit` + thông báo `received`; thứ tự khóa công dân (`FOR SHARE`, còn hoạt động) → phòng ban của dịch vụ (`FOR SHARE`) → cán bộ được chọn (`FOR SHARE`) → dịch vụ (`FOR SHARE`, còn bật, phòng không đổi, `updated_at` khớp), nhất quán với D29 và các luồng admin. Transaction không hủy theo client nhưng có hạn 15s: chờ khóa quá hạn → 503, tệp đã lưu bị xóa. Email xác nhận gửi **sau commit** tới email tài khoản nếu `email_notifications` bật (lỗi chỉ log, thành công ghi `notifications.emailed_at`); tắt server chờ email đang gửi. API cần `SMTP_ADDR` / `MAIL_FROM` (Mailpit khi dev). Log `application.submit` không ghi CCCD / dữ liệu form | Khóa dịch vụ trước cán bộ gây deadlock với xóa / đổi cán bộ (Temper R1); email gửi trong transaction làm giữ khóa lâu và có thể gửi cho hồ sơ bị rollback | Gửi email trước commit; khóa dịch vụ trước cán bộ; ghi dữ liệu form vào log (lộ thông tin cá nhân) |
| D43 | API thông báo công dân (`/api/me/notifications`, `/api/me/notification-settings`; chỉ token công dân đã đổi mật khẩu, mọi query lọc `citizen_id` = người gọi). Danh sách mới nhất trước (`created_at DESC, id DESC`), trả kèm `unread_count` = tổng chưa đọc, không phụ thuộc `unread_only` / trang; thông báo của hồ sơ đã xóa mềm bị ẩn khỏi danh sách, `unread_count` và đánh dấu đã đọc (sửa ở phase 15, D50; trước đó câu này ghi `application_code` vẫn lấy cả hồ sơ đã xóa mềm). Đánh dấu đã đọc idempotent (giữ `read_at` đầu tiên), thông báo của người khác / không có → 404. Công tắc email là một cờ, `PUT` không khóa lạc quan và ghi bằng `UpdateColumn` nên không đổi `citizens.updated_at` (D36); ghi log `citizen.notification_settings` khi giá trị thực sự đổi (gửi lại giá trị đang có → 200, không ghi DB / log). **Đánh dấu đã đọc không ghi log**: ngoại lệ có chủ ý của quy tắc "mọi mutation đều ghi log". Tắt email → vẫn tạo thông báo `received` nhưng không gửi email (`emailed_at` NULL). Template 4 loại (`received`, `supplement_required` kèm ghi chú cán bộ, `approved` kèm ghi chú kết quả, `rejected` kèm lý do; ghi chú rỗng thì bỏ câu đó) để phase 16 chỉ việc gọi | Đánh dấu đã đọc chỉ là trạng thái hiển thị, ghi log sẽ làm ngập nhật ký của admin (mỗi lần mở trang là một dòng); `unread_count` độc lập bộ lọc để chuông ở header luôn đúng; không đổi `updated_at` thì form hồ sơ đang mở không bị 409 giả; 404 thay vì 403 để không lộ thông báo của người khác | Ghi log mọi lần đọc → ngập log; `unread_count` chỉ đếm trong trang / bộ lọc → số trên chuông sai; khóa lạc quan cho công tắc email → một cờ, ghi sau thắng là đủ; trả 403 cho thông báo của người khác → lộ sự tồn tại |
| D44 | Package `workflow` là nguồn duy nhất của bảng thao tác mục 4: `Can(actor, state, action)` và `AllowedActions(actor, state)` (trả `allowed_actions` cho UI). Kiểm người thao tác trước trạng thái: `ErrNotAllowed` → 404 với công dân / 403 với cán bộ, `ErrWrongState` → 409; hồ sơ đã trả kết quả chặn mọi thao tác. Phase 15 / 16 phải gọi package này và khóa dòng hồ sơ trước cán bộ / phòng ban | Luật nằm một chỗ, test bảng actor × trạng thái × thao tác không cần DB; kiểm người trước để người không có quyền không dò được trạng thái hồ sơ | Mỗi service tự kiểm → luật lệch nhau giữa công dân và cán bộ; kiểm trạng thái trước → lộ trạng thái hồ sơ của người khác |
| D45 | API hồ sơ của tôi (`/api/me/applications`, chỉ token công dân đã đổi mật khẩu; mọi truy vấn lọc `citizen_id` = người gọi). Danh sách mới nộp trước (`submitted_at DESC, id DESC`), `status` sai → 422. Chi tiết tra theo mã, hồ sơ của người khác / không có / mã sai dạng → 404; dịch vụ lấy cả khi đã xóa mềm; `form_fields` là bản chụp lúc nộp. Tải tài liệu: `attachment`, `filename*` UTF-8, `nosniff`, mime đã lưu, tài liệu của hồ sơ khác → 404. Nộp bổ sung (`POST .../supplements`, `note` ≤ 2000 + `file_1`..`file_10`, ≥ 1 tệp): kiểm chủ hồ sơ và trạng thái **trước khi đọc body**, rồi một transaction khóa hồ sơ `FOR UPDATE` → tài liệu `supplement` (`field_key` NULL) → `supplement_required` thành `processing` (người giữ không đổi) → history `supplement`; lỗi thì xóa tệp đã lưu. Ghi log `application.supplement` không kèm ghi chú | 404 thay vì 403 để không lộ hồ sơ; kiểm trước body để người không có quyền không bắt server nhận tệp lớn; ghi chú của công dân có thể chứa dữ liệu riêng nên không đưa vào nhật ký admin | Trả 403 cho hồ sơ người khác → lộ sự tồn tại; đọc body rồi mới kiểm → tốn băng thông cho request chắc chắn bị từ chối; đưa ghi chú vào log → rò rỉ dữ liệu |
| D46 | Dòng thời gian cho công dân (tăng dần) ẩn tên / id cán bộ; `forward` chỉ hiện "Hồ sơ được chuyển xử lý", không ghi chú nội bộ. Nội dung gửi công dân vẫn hiện (ghi chú yêu cầu bổ sung, lý do từ chối, ghi chú kết quả, trả kết quả, ghi chú bổ sung của chính họ); ghi chú lọc theo danh sách cho phép (`request_supplement`, `reject`, `approve`, `return_result`, `upload_response`, `supplement`), thao tác thêm sau mặc định không hiện ghi chú. Trạng thái `received` giữ nhãn "Đã tiếp nhận" ở mọi nơi công dân thấy (hồ sơ gần đây, thông báo, email, chi tiết) | Tin nhắn chuyển nội bộ và tên cán bộ không dành cho công dân; một nhãn thống nhất tránh công dân thấy hai tên cho cùng một trạng thái | Hiện tên cán bộ → lộ thông tin nội bộ; nhãn "Đang chờ" riêng cho công dân → lệch với thông báo / email đã gửi |
| D47 | Phạm vi xem hồ sơ của cán bộ viết một lần ở `repository.ApplicationScope` (list / chi tiết / tải tài liệu / đánh dấu đã xem; phase 16–17 dùng lại). Super admin: mọi hồ sơ. Manager: hồ sơ của phòng mình, hồ sơ đang ở cán bộ phòng mình (kể cả cán bộ đã xóa mềm), hồ sơ tôi đang giữ, hồ sơ tôi từng thao tác / từng nhận; manager chưa thuộc phòng nào chỉ còn các phần "tôi". Staff: hồ sơ tôi đang giữ, từng thao tác / từng nhận. Hồ sơ xóa mềm không bao giờ nằm trong phạm vi. Ngoài phạm vi → 404 | Một nơi viết luật nên list, chi tiết và export không lệch nhau; phần "tôi từng thao tác / nhận" giữ hồ sơ đã chuyển đi hoặc sang phòng khác vẫn xem được việc của mình; 404 không lộ hồ sơ tồn tại | Mỗi truy vấn tự viết điều kiện → lệch phạm vi giữa các màn; chỉ lọc theo phòng → manager mất hồ sơ vừa chuyển đi, hồ sơ nằm ở cán bộ đã xóa mềm biến mất khỏi phòng |
| D48 | `GET /api/admin/applications` có `tab`: `holding` (tôi đang giữ, chưa trả kết quả, kèm `received_at`, mới nhận trước), `handled` (tôi từng thao tác, nay không còn giữ hoặc đã trả kết quả, kèm thao tác cuối của tôi + người đang giữ, suy ra từ history theo D17), `all` (toàn bộ phạm vi, chỉ manager / super admin; staff → 422). Mặc định: super admin `all`, còn lại `holding`. `citizen_q` = họ tên (không dấu) / email / CCCD người nộp; `from` / `to` = ngày nộp theo giờ Việt Nam, gồm cả ngày cuối; tham số sai → 422; mỗi dòng có `is_new`. Chi tiết trả thêm người nộp (họ tên, CCCD, SĐT, email), người đang giữ, dòng thời gian đầy đủ (người thao tác, người nhận, ghi chú kể cả tin nhắn chuyển nội bộ), `allowed_actions` lấy từ `workflow.AllowedActions` (hồ sơ chỉ xem thì rỗng) | Hộp việc suy ra từ history nên không thêm bảng (D17); cán bộ cần thấy đủ ghi chú nội bộ, khác với công dân (D46); `allowed_actions` để UI phase 16 chỉ hiện nút hợp lệ | Thêm bảng lượt giữ hồ sơ → thêm một nơi phải đồng bộ; dùng chung dòng thời gian của công dân → cán bộ mất tên người thao tác và tin nhắn chuyển |
| D49 | Badge "hồ sơ mới": `applications.assignee_seen_at` NULL = người đang giữ chưa mở xem. `GET /api/admin/applications/unseen-count` → `{count}` (hồ sơ tôi giữ, chưa xem, chưa trả, chưa xóa). `POST /api/admin/applications/:id/seen` → 204, chỉ người đang giữ ghi `now()` và chỉ lần đầu (người khác / gọi lại: 204, không đổi; ngoài phạm vi → 404), không ghi log, không đổi `updated_at` (`UpdateColumn`). Nộp bổ sung đặt lại NULL; chuyển hồ sơ (phase 16) cũng đặt lại NULL. Cả hai đặt NULL ngay trong câu `UPDATE` đổi trạng thái / người giữ (`UpdateStatusFields`), không có lần ghi riêng. Migration điền `now()` cho hồ sơ đã giao từ trước để triển khai không làm mọi hồ sơ đang giữ hiện "mới" | Trạng thái hiển thị, giống đánh dấu đã đọc của công dân (D43): ghi log sẽ ngập nhật ký, đổi `updated_at` sẽ làm form đang mở bị 409 giả; cột nằm trên chính hồ sơ vì tại một thời điểm chỉ có một người giữ; index riêng cho đếm badge | Ghi log mỗi lần mở → ngập log; bảng "đã xem" riêng → thừa vì chỉ người đang giữ có nghĩa; không backfill → mọi hồ sơ cũ hiện "mới" |
| D50 | `DELETE /api/admin/applications/:id`: chỉ super admin (staff / manager → 403 theo RBAC), chỉ hồ sơ đã trả kết quả, khác → 409; xóa mềm, khóa dòng hồ sơ `FOR UPDATE`, giữ tài liệu / lịch sử / thông báo, ghi log `application.delete`. Thông báo của hồ sơ đã xóa mềm bị ẩn khỏi công dân (danh sách, `unread_count`; đánh dấu đã đọc → 404; dòng vẫn giữ trong DB), khớp bảng xóa mềm "ẩn theo hồ sơ"; sửa lại D43 vốn ghi `application_code` vẫn lấy cả hồ sơ đã xóa mềm | Xóa hồ sơ đang xử lý sẽ bỏ rơi người giữ và công dân; công dân không nên còn thấy thông báo của hồ sơ đã bị xóa; giữ dòng để kiểm toán | Cho xóa hồ sơ đang mở → mất việc đang xử lý; xóa cứng → mất lịch sử kiểm toán; vẫn hiện thông báo của hồ sơ đã xóa → bấm vào là 404 |
| D51 | Luật phase 16, do user chọn, sửa bảng mục 4 và `workflow` (`State.AssigneeDepartmentID` = phòng hiện tại của người giữ): approve được ở `received` lẫn `processing` (hồ sơ tự giao cho trưởng phòng khi dịch vụ không có staff không bị kẹt); forward thêm manager của phòng người đang giữ (cạnh người giữ, manager phòng hồ sơ, super admin); reject được cả ở `supplement_required` (công dân không bổ sung thì hồ sơ không kẹt mãi); tài liệu phản hồi công dân thấy và tải ngay khi tải lên (API công dân phase 14 giữ nguyên). Hồ sơ đã trả kết quả chặn mọi thao tác. 6 endpoint ghi (forward, request-supplement, reject, approve, return-result, documents) đều 200 + chi tiết hồ sơ phía cán bộ; thứ tự lỗi: JSON hỏng 400 → 404 ngoài phạm vi → 403 sai người → 409 sai trạng thái → 422 body (`note` / `reason` / `message` trim, ≤ 2000 code point; Swagger ghi 400 đứng trước). Upload kiểm người / trạng thái trước khi đọc body và có `UploadLimits` | Manager phòng người giữ cần điều phối hồ sơ đã chuyển sang phòng mình (nằm trong phạm vi xem, D47); 400 trước 404 vì bind body ở mọi endpoint JSON và không lộ hồ sơ có tồn tại hay không; kiểm trước body để người không có quyền không bắt server nhận tệp | Duyệt chỉ ở `processing` → hồ sơ tự giao trưởng phòng kẹt ở `received`; chỉ reject ở hai trạng thái đầu → hồ sơ `supplement_required` kẹt mãi; ẩn phản hồi tới khi trả kết quả → đổi code công dân phase 14; thiếu `UploadLimits` → tệp > 1 MiB bị 413 |
| D52 | Mỗi thao tác một transaction: khóa dòng hồ sơ `FOR UPDATE`, hỏi lại `workflow` trên dòng đã khóa (trượt = có người vừa đổi → 409), forward khóa thêm người nhận `FOR SHARE` **sau** hồ sơ (thứ tự D44), rồi history + thông báo + đọc chi tiết; email và activity log sau commit; chờ khóa quá hạn → 503. **Dòng hồ sơ chỉ ghi một lần mỗi thao tác** (gộp `assignee_id`, `assignee_seen_at`, `status` vào một `UPDATE`; nộp bổ sung (#36) cũng theo luật này: `UpdateStatusFields` đổi `supplement_required` → `processing` và đặt `assignee_seen_at` NULL trong một câu; nộp hồ sơ chỉ `INSERT` một lần): từ lần ghi thứ hai Postgres kiểm lại mọi khóa ngoại của dòng, lấy `FOR KEY SHARE` phòng ban của hồ sơ trong lúc đang giữ khóa người nhận, và deadlock với xóa cán bộ cùng phòng (~1/40 lần chạy, 500). Người nhận forward: staff / manager đang hoạt động, chưa xóa, có phòng ban chưa xóa (không khóa dòng phòng ban), khác người gửi và người giữ; sai → 422 `to_staff_account_id`. Forward đặt lại `assignee_seen_at` (D49), history ghi người nhận + tin nhắn nội bộ (ẩn với công dân, D46), `from_status` / `to_status` chỉ khi trạng thái đổi | Khóa hồ sơ rồi hỏi lại luật để 2 thao tác đồng thời không cùng thắng, cùng cơ chế với nộp bổ sung (D45); một lần ghi tránh kiểm khóa ngoại lặp lại, nguồn deadlock | `UPDATE` có điều kiện đơn lẻ → không dựng lại được `workflow` trên dòng đã khóa; ghi dòng hồ sơ 2–3 lần → deadlock với xóa cán bộ; khóa phòng ban của người nhận → thêm một đầu khóa, đảo thứ tự với xóa phòng |
| D53 | Xóa phòng ban (user chọn, như chuyển phòng cán bộ D25) bị chặn 409 khi thành viên còn giữ hồ sơ chưa trả kết quả của phòng khác (hồ sơ forward tới họ), ngoài điều kiện hồ sơ của phòng (D24). Đếm **sau** `DetachAll`: forward đang chạy khóa dòng cán bộ nhận `FOR SHARE` nên `DetachAll` (UPDATE dòng cán bộ) phải chờ nó commit rồi mới đếm và thấy hồ sơ vừa chuyển; forward tới sau thấy cán bộ hết phòng ban → 422. Thất bại thì rollback cả việc gỡ | Gỡ phòng ban mà để người giữ hồ sơ phòng khác mất phòng sẽ làm hồ sơ rơi khỏi phạm vi manager (D47) và `AssigneeDepartmentID` rỗng; đếm trước khi gỡ thì forward xen giữa lọt qua | Xóa mà bỏ mặc hồ sơ đang giữ → hồ sơ đứng ở người không còn phòng; đếm trước `DetachAll` → race với forward; khóa phòng ban trong forward → thêm khóa thứ ba, deadlock |
| D54 | Thông báo + email cho công dân (template phase 13, D43) khi request-supplement (kèm ghi chú), reject (kèm lý do), approve (kèm ghi chú kết quả, rỗng thì bỏ câu đó); gửi sau commit theo công tắc `email_notifications`. return-result và tải tài liệu phản hồi **không** tạo thông báo (enum `notifications.type` chỉ 4 loại). approve / reject ghi `decided_at`; reject ghi `rejection_reason`; approve ghi `result_note` (rỗng → NULL); return-result ghi `returned_at`. Activity log `application.forward` / `request_supplement` / `reject` / `approve` / `return_result` / `upload_response`, mô tả có mã hồ sơ (forward thêm tên người nhận), **không** kèm ghi chú / lý do / tin nhắn | Nội dung ghi chú có thể chứa dữ liệu riêng của công dân nên không đưa vào nhật ký admin (như D45); không thêm loại thông báo vì trả kết quả chỉ là đóng hồ sơ giấy, công dân đã nhận thông báo ở bước duyệt / từ chối | Ghi chú vào log → rò rỉ dữ liệu; thông báo thêm khi trả kết quả → lặp thông báo duyệt, cần migration sửa CHECK |
| D55 | Cột CSV chung cho export và import (`dto/csv_columns.go`): mã cột tiếng Anh, giá trị dạng mã (`department_code`, `category_code`, `role`). File export = cột import + cột chỉ đọc (ghi sau), import bỏ qua cột lạ → export rồi import lại được | Một nguồn cột, không lệch hai chiều; mã ổn định khi đổi tên hiển thị | Tiêu đề tiếng Việt: chuẩn hóa Unicode NFD trên Mac làm so khớp tiêu đề sai |
| D56 | Import tất cả hoặc không: mapper dòng → DTO request sẵn có → validator sẵn có; kiểm trùng trong file và trong DB theo đúng partial unique index (chỉ bản ghi chưa xóa); gom ≤ 100 lỗi → 422 `import_invalid`. Ghi trong một transaction có timeout (quá hạn → 503): khóa `FOR SHARE` lĩnh vực rồi phòng ban theo id tăng dần, `CreateInBatches`, không UPDATE dòng đã khóa (D52). Unique violation hoặc deadlock `40P01` → 409. Hash mật khẩu mặc định một lần cho cả file | Luật nhập tay và import không lệch; thứ tự khóa cố định tránh deadlock; hash một lần giữ bcrypt ngoài đường găng | Gọi `Create` từng dòng: không tất cả hoặc không, và bcrypt ~6 phút cho 5000 dòng |
| D57 | Mặc định khi import: tài khoản `must_change_password = true` (mật khẩu `DEFAULT_USER_PASSWORD`; trống / yếu / còn là giá trị mẫu `change-me…` → 503, vì mật khẩu dùng chung và công dân đăng nhập bằng CCCD); dịch vụ `is_active = false`, `form_fields` rỗng (bật sau khi cấu hình form); phòng ban không có cột trưởng phòng (đặt sau ở trang phòng ban); cán bộ chặn `super_admin`, bắt buộc `department_code`; không kiểm trùng SĐT cán bộ (không có unique index). Log `<entity>.import` ghi sau commit | Import không tự bật thứ chưa kiểm duyệt và không tạo tài khoản đặc quyền; luật trùng bám index thật | Bật dịch vụ ngay khi import; cho import super_admin; kiểm trùng SĐT cán bộ ở tầng ứng dụng |
| D58 | Tương thích Excel: ghi BOM; `Sanitize` chống CSV injection (thêm `'` trước ô bắt đầu `=` `+` `-` `@` tab CR) và import nghịch đảo chính xác (`Unsanitize`); ô chỉ gồm chữ số và `-` (bắt đầu bằng chữ số) ở cột CCCD / SĐT / mã / ngày sinh bọc `="…"` để giữ số 0 và không bị Excel đổi thành ngày (`UnwrapExcelText` khi đọc, chỉ gỡ đúng dạng đó); reader nhận `;` lẫn `,` theo dòng header; ô `="…"` trần không bọc ngoặc CSV → lỗi file; file có NUL → lỗi file (Postgres không nhận 0x00) | Mở bằng Excel không chạy công thức, không mất số 0, sửa rồi lưu lại vẫn import được, round-trip đúng | Chỉ thêm `'` cho mọi ô (không round-trip); chỉ nhận `,` (Excel locale VN lưu `;`) |
| D59 | Export: stream keyset theo id, 500 dòng / lô, mỗi lô một truy vấn (không transaction dài); kiểm quyền và bộ lọc trước byte đầu nên lỗi sớm vẫn là JSON; lỗi sau khi đã gửi → cắt kết nối (`http.ErrAbortHandler`), request log vẫn ghi. Activity log `<entity>.export` đúng một lần kèm bộ lọc (`citizen_q` chỉ ghi "có", không ghi nội dung); dừng giữa chừng ghi "đã ghi tối đa N dòng" (cận trên số dòng client có thể đã nhận). `Cache-Control: no-store`. Export hồ sơ giữ tên / CCCD của bản ghi đã xóa mềm (giống danh sách, D47); `processing_days` = ngày VN `decided_at` − ngày VN `submitted_at` (trống nếu chưa quyết định) | Bộ nhớ phẳng với bảng lớn; log truy vết dữ liệu cá nhân không đếm thiếu | Đọc hết vào bộ nhớ; một transaction cho cả export |
| D60 | Idempotency key (#32): header `Idempotency-Key` UUID tùy chọn (sai → 400) lưu ở `applications.idempotency_key`, unique theo (công dân, key). Precheck trước khi đọc body: key đã có → 201 trả hồ sơ cũ + `Idempotent-Replayed: true`; hai request song song cùng key thì `INSERT` thua bắt `23505` → replay; hồ sơ của key đã xóa mềm → 409. Unique index mới chỉ làm hai request cùng (công dân, key) chờ nhau, không tạo vòng chờ khóa | Cùng transaction với việc tạo hồ sơ nên không có khoảng hở giữa "đã tạo" và "đã ghi key"; precheck để replay không tốn đọc body / lưu tệp | Redis: không cùng transaction với DB, mất key thì nộp trùng; kiểm trùng theo thời gian (cùng dịch vụ trong N giây): chặn nhầm người nộp hai hồ sơ thật |
| D61 | Giới hạn upload theo công dân (nộp hồ sơ + nộp bổ sung) trong Redis: 1 request đồng thời, 10 request / 10 phút; vượt → 429 + `Retry-After`; Redis lỗi → 503 (fail closed). Mọi request upload đều bị đếm, kể cả 422 / 413 và replay cùng key; middleware chạy trước khi đọc body | Giới hạn để chặn tốn tài nguyên, nên bỏ qua khi kho đếm lỗi là mở cửa cho đúng kiểu lạm dụng cần chặn; không đếm request lỗi thì spam tệp sai không bị chặn | Fail open khi Redis lỗi: mất giới hạn đúng lúc hệ thống yếu |
| D62 | Dọn tệp: chỉ xóa tệp đã lưu khi chắc chắn transaction rollback trước COMMIT; COMMIT lỗi mà không rõ kết quả thì giữ tệp (xóa nhầm tệp của hồ sơ đã commit là mất dữ liệu). Job dọn tệp mồ côi chạy 6 giờ một lần, giữ advisory lock Postgres (nhiều instance chỉ một chạy), chỉ động vào tệp đúng mẫu `yyyy/mm/<32hex>.<pdf|jpg|png>` và `.upload-*` cũ hơn 24 giờ không còn được tham chiếu, tối đa 1000 tệp mỗi lượt | Tệp thừa chỉ tốn chỗ, tệp mất là mất hồ sơ nên lệch về giữ lại; mẫu đường dẫn + tuổi + trần xóa giới hạn thiệt hại nếu cấu hình sai | CLI chạy tay: không ai nhớ chạy, tệp mồ côi tích tụ |
| D63 | (Chế độ `EMAIL_TRANSPORT=memory`; chế độ mặc định `queue` thay bằng D68) Email thông báo đi qua hàng đợi có giới hạn: 4 worker, sức chứa 256; đầy thì bỏ email và ghi WARN (thông báo trong ứng dụng vẫn còn, `emailed_at` NULL). Tắt server xả hàng đợi tối đa 15 giây | Gửi email không được giữ request hay tạo goroutine vô hạn khi SMTP chậm; email chỉ là kênh phụ | Outbox (bảng + worker bền): đúng hơn nhưng vượt phạm vi issue này |
| D64 | Công dân tự đăng ký ghi activity log `citizen.register` (nhãn "Công dân tự đăng ký"; entity `citizen`; người thực hiện là chính công dân vừa tạo; mô tả chỉ có họ tên và CCCD đã che, không có mật khẩu), ghi sau khi `INSERT` thành công trong `CitizenAuthService.Register`; đăng ký bị từ chối (sai dữ liệu, trùng liên hệ) không có mutation nên không ghi. Mọi thao tác ghi dữ liệu đều ghi log; ngoại lệ chỉ có đánh dấu thông báo đã đọc (D43) và đánh dấu hồ sơ đã xem (D49) | Rà soát phase 19 phát hiện đăng ký là route ghi duy nhất của công dân chưa có log, trong khi công dân do admin tạo (`citizen.create`) đã có; requirement yêu cầu ghi toàn bộ hoạt động | Không ghi (tài khoản tự tạo lọt khỏi nhật ký); ghi với người thực hiện rỗng (không biết ai tạo) |
| D65 | Email kết quả (approved / rejected) gửi thành công → worker trong một tx khóa hồ sơ, ghi `emailed_at` + `returned_at` + history `return_result` (actor = người quyết định, note tự động "Tự động trả kết quả sau khi gửi email cho công dân") + log `application.return_result` sau commit (best-effort, ngoài tx: history nằm trong tx còn log có thể mất, không atomic; D54 giữ nguyên ý này); công dân không nhận email → trả ngay trong tx quyết định (gộp vào UPDATE, D52, note "Tự động trả kết quả (công dân không nhận email)"); emailer nil → tắt tự động, chỉ trả tay; email lỗi / bị bỏ → nút tay dự phòng; tx worker lỗi (hoặc quá `autoReturnTimeout` 15s) → vẫn ghi `emailed_at` riêng, log ERROR (quá hạn `DeadlineExceeded` log WARN), không retry, hồ sơ chờ nút tay dự phòng. **D6:** quyết định là bước cuối, tài liệu phản hồi (`upload_response`) phải tải TRƯỚC khi duyệt / từ chối (chỉ khi received / processing / supplement_required); FE nhắc trong dialog duyệt / từ chối. Hệ quả: tab "đã xử lý" của người duyệt hiển thị "Đã trả kết quả" ngay sau khi hồ sơ tự trả; FE tự tải lại chi tiết 2s x 5 lần sau quyết định để nút "Trả kết quả" tự ẩn | Người dùng yêu cầu: gửi email xong là coi như trả kết quả, công dân đã nhận kết quả qua email; hồ sơ không còn kẹt ở approved / rejected | Bỏ hẳn nút trả tay (kẹt khi email lỗi); actor = system (vi phạm CHECK `chk_application_histories_actor`, cần migration); mốc = lúc xếp hàng đợi (email có thể không đi) |
| D66 | Email HTML + email tài khoản: `mailer.Message` có thêm `HTML`; SMTP dựng `multipart/alternative` (text trước, HTML sau) bằng thư viện chuẩn (`mime/multipart` + `net/smtp`), không đổi thư viện; `Message.HTML` rỗng thì vẫn email text một phần. Package `emailtemplate` (embed.FS, parse một lần lúc khởi động): 1 layout + 2 khối `notification` (title / body lấy từ `Notification`, nút "Xem hồ sơ" → `{APP_BASE_URL}/applications/{mã}`) và `account_created`. Hàng đợi D63 tách thành `EmailOutbox` dùng chung. Admin tạo công dân / cán bộ (chỉ `Create` của super admin) → sau commit xếp email tên đăng nhập (CCCD / email) + mật khẩu tạm + link `/login` / `/admin/login`; không gửi khi tự đăng ký, import CSV, cấp lại mật khẩu (E4). Mật khẩu chỉ nằm trong thân email (RAM tới lúc gửi), log chỉ có `kind` + id. `APP_BASE_URL` kiểm lúc khởi động | Người được tạo hộ cần biết tài khoản và nơi đăng nhập; mật khẩu tạm đã bắt đổi ở lần đầu (`must_change_password`) nên giá trị của nó ngắn hạn; dùng chung outbox để SMTP chậm không giữ request và không sinh goroutine vô hạn | Đổi sang gomail.v2 / go-mail (thư viện chuẩn đã đủ gửi HTML); link đặt mật khẩu dùng một lần thay mật khẩu tạm (ngoài phạm vi, theo dõi sau); gửi cả khi cấp lại mật khẩu (E4 chốt không gửi) |
| D67 | Refresh token xoay vòng (issue #43, bước expand): access token ký EdDSA (khóa `JWT_PRIVATE_KEY`), refresh token ngẫu nhiên lưu bảng `refresh_tokens` dạng sha256. Mỗi lần refresh xoay sang token mới (`rotated_at` + `replaced_by`); trình lại token đã xoay quá 10 giây (reuse) thu hồi cả family và ghi log `auth.token_reuse`. Trong 10 giây sau lần xoay thì coi là request song song (nhiều tab cùng refresh bằng một cookie, mentor review PR #55): 409 `refresh_superseded`, không thu hồi, không ghi log, không xóa cookie (cookie dùng chung giữa các tab, lúc đó đã là token mới); cửa sổ này không cấp token nên không mở đường replay, chỉ hoãn phát hiện reuse tối đa 10 giây. Family sống tối đa `REFRESH_FAMILY_MAX_AGE` = 30 ngày kể từ lúc đăng nhập (`family_expires_at`), mỗi token `REFRESH_TOKEN_TTL`. Xoay xong dọn dòng đã hết hạn của family; dòng đã xoay được giữ tới khi chính nó hết hạn (cookie phía client hết cùng lúc), vì dọn sớm hơn (bản đầu: sau 1 ngày) thì chủ thật nghỉ vài ngày rồi trình lại token cũ chỉ nhận 401 thường, kẻ đã xoay token đó giữ phiên tới hết family. Đăng nhập dọn dòng hết hạn của cả tài khoản. `pwv` = `password_changed_at` (µs) làm mốc thu hồi: lệch mốc thì token bị từ chối; đổi / cấp lại mật khẩu, khóa, mở khóa, xóa tài khoản thu hồi mọi dòng của tài khoản và ghi mốc vào Redis `auth:revoked-acct:<typ>:<id>` (TTL = `ACCESS_TOKEN_TTL`) để bên kiểm token không đọc DB (gateway) chặn cả access token còn hạn; API tự so `pwv` / trạng thái trong DB ở mỗi request. Index tài khoản không partial (`ix_refresh_tokens_account`, thay `ix_refresh_tokens_account_active` ở bản nháp migration) | Access token ngắn hạn cần cơ chế gia hạn không bắt đăng nhập lại; refresh dùng một lần để token bị lộ chỉ dùng được tới lần refresh kế của chủ thật, và reuse là tín hiệu bị lộ; chỉ lưu hash nên DB lộ không dùng được token; không FK vì tài khoản ở hai bảng | Không có cửa sổ (bản đầu: hai tab cùng refresh thì tab chậm hơn bị coi là reuse, mất cả phiên); ân hạn trả lại token cho request trùng (mở cửa sổ replay); 401 không thu hồi trong cửa sổ (handler xóa cookie dùng chung, mất token của tab thắng); refresh token cố định không xoay; session server-side không JWT |
| D68 | Email thông báo gửi qua notification-service (issue #49, thay D63 khi `EMAIL_TRANSPORT=queue`, mặc định): `notification.created` mang `email{deliver,to,full_name,url}` (`deliver` = chế độ queue + công dân bật nhận email + có địa chỉ); service claim `processed_events`, gửi SMTP, retry 1m → 5m → 30m rồi DLQ (+ `email_deliveries` `dead`), thành công ghi `email_deliveries` `sent` + publish `notification.emailed` trước khi ack. API consume `notification.emailed` ở cả hai chế độ: ghi `emailed_at` chỉ khi NULL và tự trả kết quả hồ sơ (như D65, history actor = người duyệt / từ chối). Email tài khoản mới (mật khẩu tạm) luôn do API gửi trực tiếp, không qua outbox / RabbitMQ. `EMAIL_TRANSPORT=memory` giữ đường D63. `mailer` và `emailtemplate` chuyển sang module `events`. Lỗi hạ tầng (DB, broker) requeue có backoff, không tốn lượt retry; lỗi SMTP 5xx vĩnh viễn cũng đi hết thang retry (~36 phút trước DLQ) | Mật khẩu tạm không được nằm trong bảng / queue lưu 7 ngày; API không bị SMTP chậm kéo và email sống sót qua restart; consumer idempotent vì at-least-once | Đưa cả email tài khoản mới qua queue (lộ mật khẩu tạm trong outbox / broker); phân biệt 4xx / 5xx để DLQ sớm (phức tạp, SMTP dev không phân biệt rõ); gửi trong transaction (giữ khóa lâu) |
| D69 | Chat nội bộ (issue #51): thread 1-1 (`direct_key` unique) + thread theo hồ sơ (unique `application_id`); quyền xem thread hồ sơ lấy từ phạm vi xem hồ sơ lúc gọi (không lưu), `chat_participants` chỉ giữ trạng thái đọc / nhận push; danh sách chỉ hiện thread đã có tin; tin lưu vĩnh viễn, không activity log (ngoại lệ cố ý), event `chat.message.created` push-only. | Quyền động theo hồ sơ nên không sao chép vào bảng participant (tránh lệch khi chuyển hồ sơ); nội dung chat không thuộc nhật ký thao tác |

**Thay đổi schema:** tạo file mới bằng `make migrate-new NAME=...`, không sửa file đã merge. Thêm giá trị enum (vd. `HistoryAction` mới) phải kèm migration sửa CHECK tương ứng, nếu quên thì `TestSchema_EnumChecksMatchGoConstants` báo đỏ.

**Ngoài DB:** refresh token nằm trong cookie HttpOnly, SameSite=Strict (`citizen_refresh`, `admin_refresh`, bảng `refresh_tokens`, D67); API đặt khi đăng nhập / đổi mật khẩu / refresh và xóa khi đăng xuất. Access token EdDSA chỉ đi qua header `Authorization: Bearer` (frontend giữ trong bộ nhớ); cookie legacy `admin_token` / `citizen_token` không còn được nhận, chỉ còn được gửi Set-Cookie hết hạn để dọn trình duyệt (phase 10 gỡ). Cờ Secure mặc định bật, chạy local bằng http đặt `COOKIE_SECURE=false`. Token đăng xuất và giới hạn thử mật khẩu lưu Redis: đăng nhập 5 lần sai trong 15 phút theo tên đăng nhập (băm sha256 trong key) + IP client → 429 tới hết 15 phút, ghi lần thử trước khi kiểm mật khẩu nên gửi song song cũng không vượt; đổi mật khẩu sai mật khẩu hiện tại 5 lần / 15 phút theo tài khoản → 429. IP client mặc định là IP kết nối trực tiếp, không tin `X-Forwarded-For` vì client tự gửi được và Next rewrites chuyển nguyên header này; chạy sau Next thì mọi người dùng chung IP của Next nên giới hạn thực chất chỉ còn theo tên đăng nhập (ai biết email / CCCD là khóa được tài khoản đó 15 phút). Triển khai thật phải đặt `TRUSTED_PROXIES` = IP của Next và để proxy ngoài cùng (nginx / LB) ghi IP thật vào `X-Forwarded-For`. Flood đăng nhập / đăng ký / refresh bị rate limit GCRA theo IP, định danh và phiên đăng nhập (family refresh token) (issue #45, xem [docs/api.md](api.md#rate-limit-route-xác-thực)); chặn flood tổng thể vẫn nên có thêm ở proxy ngoài (vd. nginx `limit_req`). Redis cũng giữ cache danh mục công khai (`cache:catalog:*`, TTL 5 phút / 60 giây, xóa khi admin sửa danh mục; xem [docs/api.md](api.md#cache-danh-mục-công-khai)): dữ liệu dẫn xuất, mất thì đọc lại từ DB. File lưu ổ đĩa (`STORAGE_DIR`), DB chỉ giữ metadata; đăng nhập eID ngoài phạm vi.

## 7. Đã xác nhận với mentor (2026-10-26)

| Câu hỏi | Kết luận |
|---|---|
| Mỗi cán bộ chỉ thuộc một phòng ban? | Đúng, không kiêm nhiệm |
| Trưởng phòng lưu tên hay là tài khoản? | Là tài khoản cán bộ role manager → `departments.leader_id` |
| "Biểu mẫu cần nộp" là text hay file mẫu? | Text (`service_types.requirements`) |
| Staff có được Approve / Reject? | Không được Approve; được Reject khi tài liệu lỗi (kèm lý do). Manager duyệt / từ chối. Luồng chi tiết: mục 4 |
