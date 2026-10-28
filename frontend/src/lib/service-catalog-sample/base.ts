import type { ServiceCategory, ServiceDepartment, ServiceDetail, ServiceFormField } from "@/lib/service-catalog";

// Dữ liệu mẫu — TẠM (phase 06b): chưa có API danh mục dịch vụ (phase 09). Nhóm và loại dịch vụ theo các nhóm dịch vụ
// công trên VNeID; backend sẽ thêm cùng danh mục này vào DB rồi phase 09 xóa cả thư mục này và gọi API.
// Lệ phí, thời hạn, cơ quan tiếp nhận, giấy tờ và thông tin cần khai chỉ là số liệu minh họa, không phải quy định chính thức.

export const SAMPLE_CATEGORIES: readonly ServiceCategory[] = [
  { id: 1, name: "Đăng ký và quản lý cư trú" },
  { id: 2, name: "Cấp và quản lý căn cước" },
  { id: 3, name: "Tư pháp - Hộ tịch" },
  { id: 4, name: "Phương tiện giao thông và xuất nhập cảnh" },
  { id: 5, name: "Dịch vụ ngành Điện (EVN)" },
];

export const [CU_TRU, CAN_CUOC, TU_PHAP, GIAO_THONG, DIEN] = SAMPLE_CATEGORIES;

export const CONG_AN_PHUONG: ServiceDepartment = { name: "Công an phường", address: "Số 5 Lê Lợi, phường Trung tâm" };
export const CONG_AN_TINH: ServiceDepartment = {
  name: "Phòng Cảnh sát QLHC về TTXH - Công an tỉnh",
  address: "Số 2 Trần Hưng Đạo",
};
export const XUAT_NHAP_CANH: ServiceDepartment = {
  name: "Phòng Quản lý xuất nhập cảnh - Công an tỉnh",
  address: "Số 2 Trần Hưng Đạo",
};
export const SO_TU_PHAP: ServiceDepartment = { name: "Sở Tư pháp", address: "Số 8 Lý Thường Kiệt" };
export const HO_TICH: ServiceDepartment = { name: "Phòng Tư pháp - Hộ tịch", address: "Tầng 1, UBND quận, 12 Lê Lợi" };
export const DIEN_LUC: ServiceDepartment = { name: "Điện lực quận", address: "Số 20 Hai Bà Trưng" };

export const text = (key: string, label: string): ServiceFormField => ({ key, label, type: "text", required: true });
export const date = (key: string, label: string): ServiceFormField => ({ key, label, type: "date", required: true });
export const num = (key: string, label: string): ServiceFormField => ({ key, label, type: "number", required: true });
export const pick = (key: string, label: string, options: string[]): ServiceFormField => ({
  key,
  label,
  type: "select",
  required: true,
  options,
});

export const CCCD_COPY = "bản sao thẻ căn cước của người nộp";

// Mỗi dòng: mã, tên, nhóm, cơ quan tiếp nhận, thời hạn (ngày làm việc), lệ phí (VND, 0 = miễn phí),
// giấy tờ cần nộp (cách nhau bởi ";"), thông tin cần khai.
export type ServiceRow = [
  code: string,
  name: string,
  category: ServiceCategory,
  department: ServiceDepartment,
  processingTimeDays: number,
  fee: number,
  requirements: string,
  formFields: ServiceFormField[],
];

// toSampleServices đánh id theo thứ tự dòng (1, 2, ...) và sinh mô tả ngắn.
export function toSampleServices(rows: readonly ServiceRow[]): ServiceDetail[] {
  return rows.map(([code, name, category, department, processingTimeDays, fee, requirements, formFields], index) => ({
    id: index + 1,
    code,
    name,
    category,
    department,
    processing_time_days: processingTimeDays,
    fee,
    description: `Thủ tục ${name.toLocaleLowerCase("vi")} thuộc nhóm "${category.name}", nộp trực tuyến hoặc tại ${department.name}.`,
    requirements,
    form_fields: formFields,
  }));
}
