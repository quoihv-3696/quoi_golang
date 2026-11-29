# Wireframe trang quản trị (low-fi)

> Phase 03 · 2026-10-27 · Nguồn duy nhất: [`wireframes/wireframes.html`](wireframes/wireframes.html)

Wireframe **low-fi** cho admin web app (kèm trang chủ công dân, màn 13): chỉ chốt **bố cục, trường dữ liệu và thao tác** của từng màn trước khi code, không phải thiết kế giao diện cuối cùng (mentor: UI không quan trọng → khi code dùng block có sẵn của shadcn/ui). Vì vậy ảnh chỉ có thang xám, khung chữ nhật, một màu nhấn trung tính; dữ liệu mẫu là giả định. Các khung nét đứt in nghiêng là **ghi chú nghiệp vụ**, không phải UI.

Trường, quyền và luồng lấy từ [database-erd.md](database-erd.md) và kế hoạch triển khai các phase 05–08, 10, 15–18 (tài liệu nội bộ, không nằm trong repo).

## Bố cục chung

Mọi màn trừ 01, 02 và 13 (trang công dân, không có sidebar) dùng chung một khung (frame 1280×800):

- **Sidebar trái**: tên app "Dịch vụ công – Quản trị" + menu: Tổng quan (trang chủ, lối tắt theo role), Hồ sơ, Người dùng, Phòng ban, Dịch vụ, Tin nhắn (chat nội bộ, mọi role, mục 14), Nhật ký hoạt động, Import/Export. Mục đang mở được tô màu nhấn.
- **Header trên**: breadcrumb / tiêu đề trang · tên người dùng + badge role · nút Đăng xuất.
- **Vùng nội dung**: thanh lọc (giữ trên URL) → bảng có phân trang phía server → ghi chú.

Menu ẩn theo role (lấy role từ `GET /api/admin/me`; quyền thật vẫn kiểm ở BE):

| Mục menu | staff | manager | super_admin |
|---|:-:|:-:|:-:|
| Tổng quan | ✓ | ✓ | ✓ |
| Hồ sơ | ✓ | ✓ | ✓ |
| Người dùng | | | ✓ |
| Phòng ban | | ✓ (chỉ xem phòng mình) | ✓ |
| Dịch vụ | | ✓ (phòng mình, chỉ chỉnh cán bộ phụ trách) | ✓ |
| Nhật ký hoạt động | | | ✓ |
| Import/Export | | ✓ (chỉ export hồ sơ) | ✓ |

## 01. Đăng nhập

![01 – Đăng nhập](wireframes/01-login.png)

- Cán bộ đăng nhập bằng email + mật khẩu; không có đăng ký (tài khoản do super admin cấp).
- Một thông báo lỗi chung cho mọi trường hợp sai; sai 5 lần / 15 phút → chặn tạm (429).
- Thành công: `must_change_password` → màn 02, ngược lại → Hồ sơ (09).

## 02. Đổi mật khẩu lần đầu

![02 – Đổi mật khẩu](wireframes/02-change-password.png)

- Bắt buộc khi mật khẩu do admin cấp (tạo mới, import, cấp lại): mật khẩu hiện tại, mật khẩu mới, nhập lại.
- Chưa đổi thì mọi API khác trả 403 `password_change_required` → luôn quay về màn này.
- Mọi role (staff / manager / super_admin) đều có thể gặp màn này.

## 03. Danh sách người dùng

![03 – Danh sách người dùng](wireframes/03-users-list.png)

- Chỉ **super_admin**. Hai tab Công dân / Cán bộ (= lọc theo loại tài khoản).
- Tìm kiếm + lọc trạng thái; tab Cán bộ thêm lọc role, phòng ban. Nút "+ Thêm mới" mở form theo tab.
- Tab Công dân: cột CCCD, họ tên, ngày sinh, SĐT, email, trạng thái, số hồ sơ đã nộp.

## 04. Thêm / sửa người dùng

![04 – Form người dùng](wireframes/04-user-form.png)

- Công dân: CCCD (12 số, không sửa sau khi tạo), họ tên, ngày sinh, giới tính, email, SĐT, địa chỉ thường trú / liên hệ.
- Cán bộ: email (tên đăng nhập), họ tên, SĐT, địa chỉ, role staff/manager, phòng ban (bắt buộc).
- Mật khẩu ban đầu do admin cấp → tài khoản phải đổi ở lần đăng nhập đầu. Khi sửa: ẩn ô mật khẩu.

## 05. Chi tiết người dùng

![05 – Chi tiết người dùng](wireframes/05-user-detail.png)

- Chỉ **super_admin**: xem thông tin, trạng thái, số hồ sơ đang giữ (cán bộ) / đã nộp (công dân).
- Thao tác: Sửa, Cấp lại mật khẩu, Khóa / Mở khóa, Xóa — đều qua dialog xác nhận.
- Chặn: tự khóa / xóa chính mình, xóa super admin cuối cùng, xóa cán bộ còn giữ hồ sơ chưa đóng.

## 06. Phòng ban

![06 – Phòng ban](wireframes/06-departments.png)

- Bảng phòng ban (mã, tên, trưởng phòng, số cán bộ) + panel chi tiết của dòng đang chọn.
- Panel: trưởng phòng (một tài khoản manager), danh sách cán bộ, thêm cán bộ chưa có phòng ban, gỡ cán bộ.
- **super_admin** CRUD + thành viên; **manager** chỉ xem phòng ban của mình.

## 07. Danh sách dịch vụ

![07 – Danh sách dịch vụ](wireframes/07-service-types-list.png)

- Lọc theo lĩnh vực, phòng ban, đang mở / tạm đóng; cột thời hạn xử lý, lệ phí.
- "Quản lý lĩnh vực" mở dialog CRUD lĩnh vực; xóa dịch vụ còn hồ sơ đang mở → 409.
- **super_admin** toàn quyền; **manager** chỉ thấy dịch vụ phòng mình.

## 08. Thêm / sửa dịch vụ

![08 – Form dịch vụ](wireframes/08-service-type-form.png)

- Thông tin chung: mã, tên, lĩnh vực, phòng ban tiếp nhận, thời hạn (ngày), lệ phí, mô tả, giấy tờ cần nộp, đang mở.
- Trình chỉnh `form_fields` dạng bảng: key, nhãn, kiểu (text/textarea/number/date/select), bắt buộc, tùy chọn; tối đa 20 trường.
- Cán bộ phụ trách: chỉ cán bộ cùng phòng ban; manager chỉnh được mục này cho dịch vụ phòng mình.

## 09. Danh sách hồ sơ

![09 – Danh sách hồ sơ](wireframes/09-applications-list.png)

- Mọi role, dữ liệu theo phạm vi: staff = đang giữ + đã từng xử lý; manager = phòng ban mình; super_admin = tất cả.
- Lọc trạng thái, dịch vụ, khoảng ngày, tìm theo mã / người nộp; cột mã `HS-YYYYMMDD-000123`, trạng thái, người đang giữ.
- Tab Đang xử lý / Đã xử lý (staff); nút Export CSV (manager, super_admin) xuất đúng bộ lọc đang chọn.
- Đã làm ở phase 15 (`/admin/applications`, ảnh chưa vẽ lại): mọi role có tab Đang xử lý / Đã xử lý, manager và super_admin thêm tab Tất cả; lọc trạng thái, dịch vụ, người nộp (họ tên / email / CCCD), khoảng ngày nộp, trên URL; chưa có lọc theo người đang giữ trên UI (API có `assignee_id`). Hồ sơ mình đang giữ mà chưa mở xem in đậm kèm nhãn "Mới"; sidebar "Hồ sơ" có badge số hồ sơ mới.
- Phase 17: nút "Export CSV" ở trang hồ sơ (manager, super_admin) đã làm, xuất đúng tab và bộ lọc đang chọn (chỉ hồ sơ trong phạm vi); ảnh chưa vẽ lại.


## 10. Chi tiết hồ sơ + thao tác

![10 – Chi tiết hồ sơ](wireframes/10-application-detail.png)

- Thông tin người nộp, dữ liệu theo biểu mẫu dịch vụ, tệp đính kèm (nộp / bổ sung / phản hồi), timeline lịch sử chuyển tiếp.
- Panel thao tác chỉ hiện nút có trong `allowed_actions`: Chuyển tiếp (người nhận + tin nhắn), Yêu cầu bổ sung, Từ chối (lý do), Duyệt (manager / super_admin), Trả kết quả, tải tài liệu phản hồi. Ảnh vẽ panel dạng form dọc ở cột phải; bản đã làm khác bố cục, xem dòng phase 16 bên dưới.
- Frame cao 1280×1220 vì nội dung dài; trang tự làm mới mỗi 20 giây.
- Đã làm ở phase 15 (`/admin/applications/:id`, chỉ phần xem): người nộp, dữ liệu đã khai, tài liệu tải về, dòng thời gian đầy đủ, thông báo chỉ xem khi không còn giữ; super_admin có nút Xóa khi hồ sơ đã trả kết quả. Phần thao tác: xem dòng phase 16. Mở trang là đánh dấu đã xem.
- Đã làm ở phase 16 (ảnh chưa vẽ lại): thay panel dạng form bằng thanh thao tác theo `allowed_actions` và các dialog. Dialog Chuyển hồ sơ: chọn người nhận (nhóm theo phòng ban, loại người đang giữ) + tin nhắn nội bộ tùy chọn. Dialog ghi chú: Yêu cầu bổ sung và Từ chối bắt buộc nhập, Duyệt và Trả kết quả tùy chọn; bộ đếm `n/2000` tính chuỗi đã trim theo code point Unicode. Dialog riêng "Tải tài liệu phản hồi": 1–10 tệp pdf / jpg / png + ghi chú tùy chọn, công dân thấy ngay khi tải lên.

## 11. Nhật ký hoạt động

![11 – Nhật ký hoạt động](wireframes/11-activity-logs.png)

- Chỉ **super_admin**. Bộ lọc: tên người thực hiện, hành động, loại tài khoản (công dân / cán bộ), từ ngày, đến ngày; "Xóa bộ lọc" đưa về mặc định.
- Bảng (mới nhất trước): Thời gian, Hành động (nhãn tiếng Việt), Người thực hiện kèm loại, Mô tả, IP.
- "Xóa log cũ" mở dialog chọn ngày (chỉ nhận ngày cách hôm nay từ 30 ngày trở lên) → xác nhận → báo số dòng đã xóa; lần xóa cũng được ghi log.

## 12. Import / Export

![12 – Import / Export](wireframes/12-import-export.png)

- Import (**super_admin**): chọn loại công dân / cán bộ / phòng ban / dịch vụ → tải file mẫu → upload CSV → bảng lỗi theo dòng / cột.
- Import kiểu tất cả hoặc không: có lỗi thì không ghi dòng nào.
- Export: nút tải CSV cho từng loại; hồ sơ có bộ lọc. **manager** chỉ thấy export hồ sơ (theo phạm vi phòng ban).
- Đã làm ở phase 17 + 18 (`/admin/import-export`, ảnh chưa vẽ lại, không vẽ lại PNG / `wireframes.html`):
  - Tab Export theo role: super_admin có 5 nút (hồ sơ, công dân, cán bộ, phòng ban, dịch vụ); manager chỉ có nút hồ sơ kèm gợi ý lọc ở trang Hồ sơ.
  - Tab Import (super_admin): chọn loại, gợi ý thứ tự "phòng ban → cán bộ; lĩnh vực phải có sẵn", nút "Tải file mẫu", chọn file `.csv` (≤ 5 MB), import. Thành công hiện toast "Đã import N …"; lỗi 422 hiện bảng Dòng / Cột / Lỗi kèm tổng số lỗi (tối đa 100 dòng).

## 13. Trang chủ công dân

![13 – Trang chủ công dân](wireframes/13-citizen-home.png)

- Trang công khai `/`, không có sidebar: header (tên site, "Danh mục dịch vụ", Đăng nhập / Đăng ký), tiêu đề + giới thiệu, ô tìm theo tên / mã dịch vụ, chip lọc theo nhóm (Tất cả + 5 nhóm), rồi danh mục chia theo nhóm; mỗi thẻ dịch vụ có tên, thời hạn, lệ phí, cơ quan tiếp nhận.
- Từ khóa và nhóm giữ trên URL (`?q=`, `?category_id=`).
- Footer có liên kết "Cán bộ đăng nhập" → `/admin/login`.
- Ảnh chỉ minh họa 2 trong 5 nhóm, mỗi nhóm 3 dịch vụ; thực tế có 5 nhóm, 21 dịch vụ.
- Tạm thời (đến phase 09): danh mục là dữ liệu mẫu trong frontend, lệ phí / thời hạn không phải số chính thức.

## 14. Chat nội bộ (đã làm ở issue #52, chưa có ảnh)

Cả cán bộ mọi role; mục sidebar "Tin nhắn" kèm badge chưa đọc. Chi tiết hành vi: [frontend.md](frontend.md#chat-nội-bộ).

```text
Desktop /admin/messages?thread=12
+----------------------+-----------------------------------------+
| Cuộc trò chuyện [Nhắn tin] | < (chỉ mobile)  Hồ sơ HS-2026…  [Xem hồ sơ] |
|----------------------|-----------------------------------------|
| > Hồ sơ HS-…     (2) |          [ Tải tin cũ hơn ]             |
|   Trần Văn B      1  |  Trần Văn B                              |
|   ...  [Tải thêm]    |  (tin của người khác, nền xám)           |
|                      |                     (tin của mình) ---->|
|                      |-----------------------------------------|
|                      | [Nhập tin nhắn…                  ] [Gửi] |
|                      | (lỗi / 429 ở đây)               12/2000  |
+----------------------+-----------------------------------------+

Mobile (< md): một cột
  /admin/messages            -> danh sách thread
  /admin/messages?thread=12  -> khung trò chuyện, nút "<" về danh sách

Panel "Trao đổi nội bộ" (cuối chi tiết hồ sơ, cao 28rem)
+---------------------------------------------------+
| Trao đổi nội bộ                                   |
| [ khung trò chuyện như trên, không có cột danh sách ] |
| [Nhập tin nhắn…                          ] [Gửi]  |
+---------------------------------------------------+
```

- Chưa chọn thread: "Chọn một cuộc trò chuyện". Mất quyền (404): thông báo không có quyền, không có ô soạn.
- Nút "Nhắn tin" mở hộp thoại tìm cán bộ (danh bạ), chọn người để mở / tạo thread 1-1.

## Luồng công dân

Phía công dân có site riêng (không nằm trong 12 màn quản trị ở trên):

- `/`: danh mục dịch vụ, 5 nhóm theo VNeID (cư trú; căn cước; tư pháp - hộ tịch; phương tiện giao thông và xuất nhập cảnh; dịch vụ ngành Điện EVN), tìm và lọc nhóm (màn 13).
- `/services/:id`: chi tiết dịch vụ — giấy tờ cần chuẩn bị, mã, thời hạn, lệ phí, cơ quan tiếp nhận + địa chỉ, thông tin cần khai; nút "Nộp hồ sơ trực tuyến" dẫn tới `/services/:id/apply`.
- `/services/:id/apply`: form nộp hồ sơ (phase 12) — các trường đang bật của dịch vụ, mỗi giấy tờ một ô chọn tệp, nút "Nộp hồ sơ" khóa khi đang gửi; lỗi 422 hiện theo ô; nộp xong hiện mã hồ sơ + liên kết về `/profile`. Khách → `/login?next=…`, phải đổi mật khẩu → `/profile/password`. Hết phiên khi đang nộp (#32) → hộp thoại đăng nhập lại tại chỗ, giữ nguyên form và tệp đã chọn (không chuyển trang); giới hạn tệp (dung lượng, số tệp, loại) lấy từ `GET /api/upload-limits`, nộp bổ sung ở `/applications/:code` dùng chung. Ảnh chưa vẽ lại.
- `/applications`: hồ sơ của tôi (phase 14) — danh sách mới nộp trước, lọc trạng thái + trang trên URL; mỗi dòng dẫn tới `/applications/:code`. Header desktop có mục "Hồ sơ của tôi".
- `/applications/:code`: chi tiết hồ sơ (phase 14) — khối kết quả, dữ liệu đã khai theo nhãn của bản chụp form, tài liệu theo nhóm có nút tải, dòng thời gian (ẩn tên cán bộ và tin nhắn chuyển nội bộ), form nộp bổ sung khi `supplement_required`; tự tải lại 30s khi tab hiện. Mã hồ sơ ở `/profile` và `/notifications` dẫn tới đây.
- `/notifications`: thông báo của công dân (phase 13) — lọc Tất cả / Chưa đọc (trên URL), phân trang, bấm để đánh dấu đã đọc, "Đánh dấu tất cả đã đọc", công tắc nhận email; header có chuông kèm số chưa đọc (`9+`), tải lại mỗi 60s và khi quay lại tab. Khách → `/login?next=…` (giữ bộ lọc / trang), phải đổi mật khẩu → `/profile/password`.
- `/login` (CCCD + mật khẩu) và `/register` (đăng ký xong tự đăng nhập); header hiện tên công dân + Đăng xuất.
- Luồng sau dùng được cả trên site lẫn Swagger UI; trên site, bước theo dõi / bổ sung nằm ở `/applications` và `/notifications`:

```mermaid
flowchart TD
    A(["Công dân mở Swagger UI"]) --> B{"Đã có tài khoản?"}
    B -- "Chưa" --> C["Đăng ký bằng CCCD<br/>POST /api/auth/register"]
    B -- "Rồi" --> D["Đăng nhập CCCD + mật khẩu<br/>POST /api/auth/login"]
    C --> D
    D --> E{"Phải đổi mật khẩu?"}
    E -- "Có (admin tạo hộ / import)" --> F["Đổi mật khẩu<br/>PUT /api/me/password"]
    E -- "Không" --> G
    F --> G["Xem danh mục dịch vụ<br/>GET /api/service-categories<br/>GET /api/services"]
    G --> H["Xem chi tiết dịch vụ + form_fields<br/>GET /api/services/:id"]
    H --> I["Nộp hồ sơ: form theo dịch vụ + tải tệp<br/>POST /api/applications"]
    I --> J["Theo dõi hồ sơ của tôi<br/>GET /api/me/applications"]
    J --> K["Chi tiết + lịch sử xử lý<br/>GET /api/me/applications/:code"]
    K --> L["Nhận thông báo (+ email nếu bật)<br/>GET /api/me/notifications"]
    L --> M{"Loại thông báo"}
    M -- "received" --> J
    M -- "supplement_required" --> N["Bổ sung tài liệu<br/>POST /api/me/applications/:code/supplements"]
    N --> J
    M -- "approved / rejected" --> O["Nhận kết quả, tải tài liệu phản hồi<br/>GET /api/me/applications/:code/documents/:docId"]
```

## Cập nhật ảnh

Sửa `wireframes/wireframes.html` (mở thẳng bằng trình duyệt để xem cả 13 frame; `#s01`… để xem riêng một frame), rồi chụp lại PNG bằng Chrome headless (macOS, không cần cài gói npm):

```zsh
cd docs/wireframes && C="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
for f in 01-login 02-change-password 03-users-list 04-user-form 05-user-detail 06-departments \
         07-service-types-list 08-service-type-form 09-applications-list 10-application-detail \
         11-activity-logs 12-import-export 13-citizen-home; do
  h=800; [[ $f == 10-* ]] && h=1220
  "$C" --headless --hide-scrollbars --screenshot="$PWD/$f.png" --window-size=1280,$h "file://$PWD/wireframes.html#s${f%%-*}"
done
```
