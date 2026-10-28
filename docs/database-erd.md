# Thiết kế cơ sở dữ liệu — Public Service Management System

> v3 · 2026-10-27 · PostgreSQL 17 · migration SQL có version (golang-migrate, `backend/migrations`) · 12 bảng
> v2: tách tài khoản công dân (`citizens`, đăng nhập bằng CCCD) và tài khoản cán bộ (`staff_accounts`, đăng nhập bằng email, do super admin cấp).
> v3: chốt với mentor — trưởng phòng là tài khoản manager (`departments.leader_id`); luồng xử lý theo chuyển tiếp (forward) + bước trả kết quả.

**Sơ đồ quan hệ:** [Xem trên mermaid.live](https://mermaid.live/view#pako:eNrlWU-L3DYU_ypiTgnMbjbpLdBTllIIKYHQQMuC0FiyrawtOZK86WR3T6GE0tMSeuihlG0oJSkh6Z_TDKWHWfZ7-Jv0ybLX9lj2TkJCDp3DYlt6T0_v_X5P72kPJ4GkbHITTZja5SRSJN0TCH6UZUSZlAmj0ZHc2pKHSBsShpgEgczt15tobxIT7T7vTZzY2pxS8qijzIoljFBdi3RWOnIrMXXAA4bNPGNOQrGA8QM2JkSyLOEBMVwKJ5MpGTCtG6FaLUxikVScjSwYKZlnemhbXSmiNY9Esz0uUBATFTEkw_W13QqXKIiJoAmjaDavxQNu-GMmhjer81nKjR6Lg0eKa-TWZpfa2pMtP4CRoVS1YGsOBgtMrkfkg1wp2DFyE8dV9MzHMdfGhdDqCpVM0TVkpEeNzwJMZZA3_ibGkCBmm3tvTT7PEgmIRorpDBZkm1rR3YRRJNh_Cxu60iQw7yxbs8vG8hFRdAh1QhoedoK4zsvujuWAFJnJ3FiRtWUO3bv9zXjEARycoru3m68HRFlm1RKYUyzydMYU-vI26L1169Yuun4D6WJ5MkVm9VKgs5OzJyJCIi4Wr7Ip2o9Xf8MrTHhFapvbijOgwyOpKIbMFreskRJylkBprg2GiSJiuJ5aRi5noJojQlMgvykWp_IaTzOpjG-RME8SLEjKmiEKKan8g2WIZ1yZuC8WMUFhp3uTlCQMHaGQVQ_SxEx5d8NUSgTAFBNKAZwahM9OiuX3BBJUsfwOmfj8TbH8CTxi1GrhUzEgmHDrXHh86l03loJBSPojYDJPXLDKkICzXERmq1PZVlV7vBTAXQjtTSgLSZ4YZB3vM8BlDscKgCf4KJHBPqPtuYanDOalmXmMEgJxTSRADhPjn3KBDBd-ChMrp_zAUQpbMYCAYvEiR0mx-A1OgBxAyIcWDBSDYNPB1fKMjo5TljBTG6FlaKov9XrH3kSwMb9aYeqz6APwRucA1Yo9QbH4NbsGoGObkqcDu0EI9wcUGGfdZ50EEAGqkAjMOHLm4NKcd0VX5d-mToFchT4rcQ8bQJ8Cj87fEEA_wOTHAExf_WlZQMT_DaLtSm7z_A9Fqze_-IHRQ0Cl3dahEOg6MkbZbPgzxKEKx5UKElffl4-OBwvR97N1W1ufvRAxOiiWfwQfyGpXFr7vWBn2jUWIDhTPbJpfG1HsYc4VcziBCrlYPkP6_HQKixfLJ7mF9--5zR2AawGUyjxkrNw9dwHfhKvB-Sl6mEMCM7xY_Ju5BNihqBWsGg0uImzdiCmZ97EWMhud-1_sTtEO0D8Fs78VFmiv2uoeaClmtgxLcchZQi8OXoipiOKzF6QcRMqev5HvwOQau7T0cQ8eT2fTR0zneMIlfqa-yLSR55s2tsHjkb7icACtd283pS2dtuI7Rdvb274joSKfiFfPK7BA-rgPMX5q1tGioSrEkKWhZPMFL-SCJEOmvz3twKjP7219Bb87d3Z3t3Z2dq7f-MTHjYuKepMAbMgeYOkJZNnVIhjkZN1-NsdjVJakHGoOOMRQBD58jWq6j5zGbZNaLAI0E1swWi2JjUcOZy6TbYp10qTLNRqKS1t0st7IAxaUGAKU6U6SakHQ9eLjLAo4HRlXzORK1DQzqlg8R_sAKgPZCJ6n4JzVX-Adn18-Atv9nfGlUK0h0JIegN96nugUUmX_QFe_lI3Xcw54e-kt2_a5oPVNCaBOClfpZUl5qsDLevveKTt5wgbKTttJk7Kw9XVtqT0RLG_6uwLC4dncMP3Omaxp4z-Cs2Miocc-DTyshtzJM96pemtaV23fleqqwd7aQK0CPAdtTaa46u1FS-pdXHbZFrhSclTWB-A53Alo5wV2rmRZrTsWlw-WZtjxHd7dPQ4exYGSKfaknHrcSN9omTxsPrFshh7HOuG1gL0nq38QlZvSt0JAtxveNPLjGb6HiyrmZJZ4_WAR3TokO87GVbFGG6_TC7d326QLddwk68l2Jul8KD2S4ZxV9q4jOW2IVrZo4mZue6y3OGZBTCpceaNysXVG-1K87eZyOrd5qLqKglhMhtRWVUXZgpfc8HKuR48D2g7ntmOLTwJiZXfszU7VGKeblOi1Qp7hXq91ie8nUzRJ7T0Vp_bfEKXjYcsxIGlvcrO567H2H9vJJDfy3lwEMGjvD-CLknkUw2tIEm3f3alW_TujmZYR8bWU9Yfj_wCYtpwh) · [Mở bản chỉnh sửa](https://mermaid.live/edit#pako:eNrlWU-L3DYU_ypiTgnMbjbpLdBTllIIKYHQQMuC0FiyrawtOZK86WR3T6GE0tMSeuihlG0oJSkh6Z_TDKWHWfZ7-Jv0ybLX9lj2TkJCDp3DYlt6T0_v_X5P72kPJ4GkbHITTZja5SRSJN0TCH6UZUSZlAmj0ZHc2pKHSBsShpgEgczt15tobxIT7T7vTZzY2pxS8qijzIoljFBdi3RWOnIrMXXAA4bNPGNOQrGA8QM2JkSyLOEBMVwKJ5MpGTCtG6FaLUxikVScjSwYKZlnemhbXSmiNY9Esz0uUBATFTEkw_W13QqXKIiJoAmjaDavxQNu-GMmhjer81nKjR6Lg0eKa-TWZpfa2pMtP4CRoVS1YGsOBgtMrkfkg1wp2DFyE8dV9MzHMdfGhdDqCpVM0TVkpEeNzwJMZZA3_ibGkCBmm3tvTT7PEgmIRorpDBZkm1rR3YRRJNh_Cxu60iQw7yxbs8vG8hFRdAh1QhoedoK4zsvujuWAFJnJ3FiRtWUO3bv9zXjEARycoru3m68HRFlm1RKYUyzydMYU-vI26L1169Yuun4D6WJ5MkVm9VKgs5OzJyJCIi4Wr7Ip2o9Xf8MrTHhFapvbijOgwyOpKIbMFreskRJylkBprg2GiSJiuJ5aRi5noJojQlMgvykWp_IaTzOpjG-RME8SLEjKmiEKKan8g2WIZ1yZuC8WMUFhp3uTlCQMHaGQVQ_SxEx5d8NUSgTAFBNKAZwahM9OiuX3BBJUsfwOmfj8TbH8CTxi1GrhUzEgmHDrXHh86l03loJBSPojYDJPXLDKkICzXERmq1PZVlV7vBTAXQjtTSgLSZ4YZB3vM8BlDscKgCf4KJHBPqPtuYanDOalmXmMEgJxTSRADhPjn3KBDBd-ChMrp_zAUQpbMYCAYvEiR0mx-A1OgBxAyIcWDBSDYNPB1fKMjo5TljBTG6FlaKov9XrH3kSwMb9aYeqz6APwRucA1Yo9QbH4NbsGoGObkqcDu0EI9wcUGGfdZ50EEAGqkAjMOHLm4NKcd0VX5d-mToFchT4rcQ8bQJ8Cj87fEEA_wOTHAExf_WlZQMT_DaLtSm7z_A9Fqze_-IHRQ0Cl3dahEOg6MkbZbPgzxKEKx5UKElffl4-OBwvR97N1W1ufvRAxOiiWfwQfyGpXFr7vWBn2jUWIDhTPbJpfG1HsYc4VcziBCrlYPkP6_HQKixfLJ7mF9--5zR2AawGUyjxkrNw9dwHfhKvB-Sl6mEMCM7xY_Ju5BNihqBWsGg0uImzdiCmZ97EWMhud-1_sTtEO0D8Fs78VFmiv2uoeaClmtgxLcchZQi8OXoipiOKzF6QcRMqev5HvwOQau7T0cQ8eT2fTR0zneMIlfqa-yLSR55s2tsHjkb7icACtd283pS2dtuI7Rdvb274joSKfiFfPK7BA-rgPMX5q1tGioSrEkKWhZPMFL-SCJEOmvz3twKjP7219Bb87d3Z3t3Z2dq7f-MTHjYuKepMAbMgeYOkJZNnVIhjkZN1-NsdjVJakHGoOOMRQBD58jWq6j5zGbZNaLAI0E1swWi2JjUcOZy6TbYp10qTLNRqKS1t0st7IAxaUGAKU6U6SakHQ9eLjLAo4HRlXzORK1DQzqlg8R_sAKgPZCJ6n4JzVX-Adn18-Atv9nfGlUK0h0JIegN96nugUUmX_QFe_lI3Xcw54e-kt2_a5oPVNCaBOClfpZUl5qsDLevveKTt5wgbKTttJk7Kw9XVtqT0RLG_6uwLC4dncMP3Omaxp4z-Cs2Miocc-DTyshtzJM96pemtaV23fleqqwd7aQK0CPAdtTaa46u1FS-pdXHbZFrhSclTWB-A53Alo5wV2rmRZrTsWlw-WZtjxHd7dPQ4exYGSKfaknHrcSN9omTxsPrFshh7HOuG1gL0nq38QlZvSt0JAtxveNPLjGb6HiyrmZJZ4_WAR3TokO87GVbFGG6_TC7d326QLddwk68l2Jul8KD2S4ZxV9q4jOW2IVrZo4mZue6y3OGZBTCpceaNysXVG-1K87eZyOrd5qLqKglhMhtRWVUXZgpfc8HKuR48D2g7ntmOLTwJiZXfszU7VGKeblOi1Qp7hXq91ie8nUzRJ7T0Vp_bfEKXjYcsxIGlvcrO567H2H9vJJDfy3lwEMGjvD-CLknkUw2tIEm3f3alW_TujmZYR8bWU9Yfj_wCYtpwh) · [Ảnh PNG](./images/database-erd.png)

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
| BR1 | Công dân đăng nhập bằng CCCD 12 số; không sửa CCCD sau khi tạo. Không nhận CMND 9 số (hết hiệu lực từ 01/01/2025 theo Luật Căn cước 2023) | `citizens.citizen_id_number` UNIQUE; API không cập nhật cột này |
| BR2 | Cán bộ đăng nhập bằng email; chỉ super admin tạo tài khoản cán bộ, cán bộ không tự đăng ký | `staff_accounts.email` UNIQUE không phân biệt hoa thường (`lower(email)`); không có API đăng ký cho cán bộ |
| BR3 | Mật khẩu do admin cấp phải đổi ở lần đăng nhập đầu | `must_change_password` trên cả 2 bảng tài khoản |
| BR4 | Nộp hồ sơ → sinh mã tự động, không trùng | `applications.code` UNIQUE, lấy từ sequence `application_code_seq` |
| BR5 | Mỗi dịch vụ có bộ thông tin riêng | `service_types.form_fields` (định nghĩa) + `applications.form_data` (dữ liệu), kiểu JSONB |
| BR6 | Luồng: received → processing → (supplement_required ⇄ processing) → approved / rejected → trả kết quả (xem mục 4) | `applications.status` FK `application_statuses`; `applications.returned_at`; mỗi thao tác ghi 1 dòng `application_histories` |
| BR7 | Staff thao tác trên hồ sơ đang giữ, xem lại hồ sơ đã từng xử lý; Manager thấy hồ sơ của phòng ban hoặc đang nằm ở cán bộ trong phòng ban; Super Admin thấy tất cả | `applications.assignee_id`, `applications.department_id`, `staff_accounts.department_id`, `application_histories.staff_account_id` |
| BR8 | Không xóa dịch vụ khi còn hồ sơ đang xử lý; không xóa phòng ban khi còn cán bộ/dịch vụ | FK `RESTRICT` + kiểm tra ở service |
| BR9 | Từ chối phải có lý do | CHECK `status <> 'rejected' OR rejection_reason IS NOT NULL` |
| BR10 | Công dân bật/tắt email thông báo | `citizens.email_notifications` |
| BR11 | Ghi lại mọi thao tác quan trọng của cả công dân và cán bộ; cho phép xóa log cũ | `activity_logs` (độc lập, xóa theo `created_at`) |
| BR12 | Khóa tài khoản | `status = 'locked'` trên cả 2 bảng tài khoản |
| BR13 | Hồ sơ chuyển giữa cán bộ bằng thao tác chuyển tiếp: chọn người nhận + tin nhắn | `applications.assignee_id` = người đang giữ; `application_histories` (action forward, `recipient_id`, `note`) |
| BR14 | Trưởng phòng là một tài khoản manager; mỗi manager làm trưởng tối đa 1 phòng | `departments.leader_id` UNIQUE, FK staff_accounts |
| BR15 | Hồ sơ mới tự giao cho staff phụ trách dịch vụ có ít hồ sơ đang mở nhất; không có → trưởng phòng | `service_assignments`, `departments.leader_id` |
| BR16 | Sau khi duyệt / từ chối, người đang giữ trả kết quả (hồ sơ giấy) → hồ sơ đóng | `applications.returned_at` |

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
    }
    service_categories {
        bigint id PK
        varchar code UK
        varchar name "lĩnh vực"
        timestamptz created_at
        timestamptz updated_at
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
        text result_note
        text rejection_reason
        timestamptz submitted_at
        timestamptz decided_at
        timestamptz returned_at "trả kết quả, đóng hồ sơ"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "soft delete"
    }
    application_documents {
        bigint id PK
        bigint application_id FK
        bigint staff_account_id FK "null = công dân tải lên"
        varchar kind "submission | supplement | response"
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
| password_changed_at | timestamptz | ✓ | lần đổi mật khẩu gần nhất (cắt về micro giây); token ghi mốc này lúc ký (claim `pwv`), khác mốc hiện tại thì bị từ chối (D22) |
| created_at, updated_at | timestamptz | | |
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
| password_changed_at | timestamptz | ✓ | lần đổi mật khẩu gần nhất (cắt về micro giây); token ghi mốc này lúc ký (claim `pwv`), khác mốc hiện tại thì bị từ chối (D22) |
| created_at, updated_at | timestamptz | | |
| deleted_at | timestamptz | ✓ | soft delete |

### departments — cơ quan / phòng ban
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(50) | | UNIQUE theo `lower(code)` |
| name | varchar(255) | | |
| address | varchar(500) | ✓ | |
| leader_id | bigint | ✓ | FK staff_accounts (RESTRICT), UNIQUE; trưởng phòng, phải là manager của phòng ban này |
| created_at, updated_at | timestamptz | | |

### service_categories — lĩnh vực
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(50) | | UNIQUE theo `lower(code)` |
| name | varchar(255) | | |
| created_at, updated_at | timestamptz | | |

### service_types — loại dịch vụ công
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| code | varchar(50) | | UNIQUE theo `lower(code)` trong các bản chưa xóa |
| name | varchar(255) | | |
| description | text | ✓ | mô tả dịch vụ |
| requirements | text | ✓ | yêu cầu hồ sơ, biểu mẫu cần nộp |
| category_id | bigint | | FK service_categories (RESTRICT) |
| department_id | bigint | | FK departments (RESTRICT), cơ quan tiếp nhận |
| processing_time_days | bigint | | CHECK > 0, thời hạn xử lý (ngày) |
| fee | bigint | | CHECK ≥ 0, lệ phí VND, 0 = miễn phí |
| form_fields | jsonb | | mặc định `[]`, xem mục 4 |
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
| form_data | jsonb | | dữ liệu theo form_fields của dịch vụ |
| result_note | text | ✓ | ghi chú kết quả |
| rejection_reason | text | ✓ | bắt buộc khi rejected (CHECK) |
| submitted_at | timestamptz | | |
| decided_at | timestamptz | ✓ | lúc approved / rejected |
| returned_at | timestamptz | ✓ | lúc trả kết quả; có giá trị = hồ sơ đã đóng |
| created_at, updated_at | timestamptz | | |
| deleted_at | timestamptz | ✓ | soft delete |

### application_documents — tài liệu đính kèm
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| application_id | bigint | | FK applications (RESTRICT) |
| staff_account_id | bigint | ✓ | FK staff_accounts (RESTRICT). Null = công dân chủ hồ sơ tải lên. CHECK: `(kind = 'response') = (staff_account_id IS NOT NULL)` |
| kind | varchar(20) | | CHECK in (submission, supplement, response) |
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
| emailed_at | timestamptz | ✓ | null = chưa / không gửi email |
| created_at | timestamptz | | |

### activity_logs — nhật ký hoạt động
| Cột | Kiểu | Null | Ràng buộc / mô tả |
|---|---|---|---|
| id | bigint | | PK |
| actor_type | varchar(20) | ✓ | CHECK in (citizen, staff); null = hệ thống hoặc đăng nhập sai (chưa xác định được tài khoản) |
| actor_id | bigint | ✓ | id trong `citizens` hoặc `staff_accounts` theo `actor_type`; không FK |
| actor_name | varchar(255) | ✓ | tên tại thời điểm thao tác |
| action | varchar(50) | | dạng `entity.verb`; hiện có `auth.login`, `auth.login_failed`, `auth.logout`, `auth.password_change`, `activity_log.purge`; các phase sau thêm vd `application.status_change` |
| entity_type | varchar(50) | ✓ | vd `application`, `staff_account`; với hành động đăng nhập là chính tài khoản đăng nhập |
| entity_id | bigint | ✓ | |
| description | text | | mô tả dễ đọc; không chứa mật khẩu, token, số CCCD đầy đủ, chuỗi đăng nhập người dùng gõ |
| ip_address | varchar(45) | ✓ | IPv4 / IPv6 |
| created_at | timestamptz | | |

### Xóa mềm và tham chiếu

`staff_accounts`, `citizens`, `service_types`, `applications` chỉ bị xóa mềm (GORM `Delete` = `UPDATE ... SET deleted_at`), nên DB không chạy `ON DELETE` nào. Mọi khóa ngoại trỏ tới 4 bảng này là `RESTRICT` (migration 000003): `DELETE` thô nhầm bị chặn thay vì âm thầm xóa / gỡ dữ liệu. Việc dọn tham chiếu là trách nhiệm của service, làm trong cùng transaction với thao tác xóa:

| Xóa mềm | Service phải làm | Phase |
|---|---|---|
| Cán bộ (`staff_accounts`) | Chặn 409 nếu còn giữ hồ sơ chưa đóng (`assignee_id`, `returned_at IS NULL`); bỏ trống `departments.leader_id`; xóa `service_assignments` của cán bộ; giữ `application_histories` / `application_documents` (kiểm toán); luôn còn ≥ 1 super admin active | 10 |
| Gỡ cán bộ khỏi phòng ban (không xóa tài khoản) | Chặn 409 nếu còn giữ hồ sơ chưa đóng; xóa `service_assignments` của cán bộ; nếu là trưởng phòng thì set `departments.leader_id = NULL` | 07 |
| Công dân (`citizens`) | Chặn 409 nếu còn hồ sơ chưa đóng; giữ hồ sơ đã đóng và thông báo (ẩn theo tài khoản) | 10 |
| Dịch vụ (`service_types`) | Chặn 409 nếu còn hồ sơ `received` / `processing` / `supplement_required`; xóa `service_assignments` của dịch vụ | 08 |
| Hồ sơ (`applications`) | Chỉ xóa hồ sơ đã trả kết quả; giữ tài liệu, lịch sử, thông báo (ẩn theo hồ sơ) và tệp trên ổ đĩa | 15 |

Truy vấn qua GORM tự loại bản đã xóa; truy vấn SQL viết tay phải thêm `deleted_at IS NULL`. Test `TestSchema_SoftDeleteLeavesReferencesForServiceToClean` khóa lại việc DB không tự dọn, mỗi phase xóa phải có test cho phần dọn của mình.

## 4. Dữ liệu cấu hình

**Seed `application_statuses`:**

| code | name | sort_order | is_final |
|---|---|---|---|
| received | Đã tiếp nhận (công dân thấy "Đang chờ") | 1 | false |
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
| forward (người nhận + tin nhắn) | Người đang giữ; manager của phòng ban; super admin | mọi trạng thái, hồ sơ chưa đóng | đổi `assignee_id`; received → processing |
| request_supplement (bắt buộc nội dung) | Người đang giữ | received, processing | supplement_required; thông báo công dân |
| supplement | Công dân chủ hồ sơ | supplement_required | processing; người giữ không đổi |
| reject (bắt buộc lý do) | Người đang giữ (staff khi tài liệu lỗi, hoặc manager); super admin | received, processing | rejected; thông báo + email |
| approve | Manager đang giữ; super admin | processing | approved; thông báo + email |
| return_result | Người đang giữ | approved, rejected | ghi `returned_at`, đóng hồ sơ |
| upload_response | Người đang giữ | hồ sơ chưa đóng | thêm tài liệu kind response |

Người nhận forward: tài khoản staff / manager đang hoạt động, đã thuộc một phòng ban (bất kỳ), khác người gửi.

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

## 5. Index

| Bảng | Index | Phục vụ |
|---|---|---|
| citizens | UNIQUE(citizen_id_number), UNIQUE(lower(email)), UNIQUE(phone), cùng WHERE deleted_at IS NULL | đăng nhập công dân; mỗi người một CCCD, một email, một SĐT |
| staff_accounts | UNIQUE(lower(email)) WHERE deleted_at IS NULL; (role); (department_id) | đăng nhập cán bộ, lọc role, cán bộ theo phòng ban |
| departments | UNIQUE(lower(code)); UNIQUE(leader_id) | mã phòng ban không trùng kể cả khác hoa thường; mỗi manager làm trưởng tối đa 1 phòng |
| service_categories | UNIQUE(lower(code)) | mã lĩnh vực không trùng kể cả khác hoa thường |
| service_types | UNIQUE(lower(code)) WHERE deleted_at IS NULL; (category_id); (department_id) | catalog lọc theo lĩnh vực |
| service_assignments | (service_type_id) | tìm cán bộ phụ trách khi tự giao |
| applications | (citizen_id, submitted_at DESC); (assignee_id, status); (department_id, status); (service_type_id) | "hồ sơ của tôi", scope Staff/Manager, chặn xóa dịch vụ |
| application_documents | (application_id) | tài liệu của một hồ sơ |
| application_histories | (application_id, created_at); (staff_account_id); (recipient_id) | timeline chi tiết; tab "Đã xử lý"; mốc "nhận lúc" |
| notifications | (citizen_id, created_at DESC); (citizen_id) WHERE read_at IS NULL | danh sách + đếm chưa đọc |
| activity_logs | (created_at); (action); (actor_type, actor_id) | lọc log, xóa log cũ |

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
| D12 | Soft delete cho citizens, staff_accounts, service_types, applications; unique chỉ tính bản chưa xóa; tham chiếu do service dọn (mục "Xóa mềm và tham chiếu") | Giữ toàn vẹn hồ sơ, lịch sử, log | Xóa cứng → mất dữ liệu tham chiếu |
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

**Thay đổi schema:** tạo file mới bằng `make migrate-new NAME=...`, không sửa file đã merge. Thêm giá trị enum (vd. `HistoryAction` mới) phải kèm migration sửa CHECK tương ứng, nếu quên thì `TestSchema_EnumChecksMatchGoConstants` báo đỏ.

**Ngoài DB:** token đăng xuất và giới hạn thử mật khẩu lưu Redis: đăng nhập 5 lần sai trong 15 phút theo tên đăng nhập (băm sha256 trong key) + IP client → 429 tới hết 15 phút, ghi lần thử trước khi kiểm mật khẩu nên gửi song song cũng không vượt; đổi mật khẩu sai mật khẩu hiện tại 5 lần / 15 phút theo tài khoản → 429. IP client mặc định là IP kết nối trực tiếp, không tin `X-Forwarded-For` vì client tự gửi được và Next rewrites chuyển nguyên header này; chạy sau Next thì mọi người dùng chung IP của Next nên giới hạn thực chất chỉ còn theo tên đăng nhập (ai biết email / CCCD là khóa được tài khoản đó 15 phút). Triển khai thật phải đặt `TRUSTED_PROXIES` = IP của Next và để proxy ngoài cùng (nginx / LB) ghi IP thật vào `X-Forwarded-For`. Chưa có giới hạn theo IP / toàn hệ thống: gửi email ngẫu nhiên không bao giờ chạm ngưỡng 5 nhưng tốn bcrypt và mỗi tên một key Redis (Redis 64MB `noeviction`, đầy thì đăng nhập / đăng xuất trả 503) — chặn flood theo IP để ở tầng proxy (vd. nginx `limit_req`), nơi có IP thật. File lưu ổ đĩa (`STORAGE_DIR`), DB chỉ giữ metadata; đăng nhập eID ngoài phạm vi.

## 7. Đã xác nhận với mentor (2026-10-26)

| Câu hỏi | Kết luận |
|---|---|
| Mỗi cán bộ chỉ thuộc một phòng ban? | Đúng, không kiêm nhiệm |
| Trưởng phòng lưu tên hay là tài khoản? | Là tài khoản cán bộ role manager → `departments.leader_id` |
| "Biểu mẫu cần nộp" là text hay file mẫu? | Text (`service_types.requirements`) |
| Staff có được Approve / Reject? | Không được Approve; được Reject khi tài liệu lỗi (kèm lý do). Manager duyệt / từ chối. Luồng chi tiết: mục 4 |
