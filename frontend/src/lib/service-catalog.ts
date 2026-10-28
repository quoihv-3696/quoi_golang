import type { ListMeta } from "@/lib/api-client";
import { SAMPLE_CATEGORIES, SAMPLE_SERVICES } from "@/lib/service-catalog-sample";

// Danh mục dịch vụ công cho trang công dân. Kiểu và chữ ký hàm theo DTO dự kiến của API phase 09
// (GET /api/service-categories, /api/services, /api/services/:id); hiện đọc dữ liệu mẫu, phase 09 chỉ thay thân hàm.

export type ServiceCategory = { id: number; name: string };
export type ServiceDepartment = { name: string; address: string | null };
export type ServiceFormField = {
  key: string;
  label: string;
  type: "text" | "date" | "number" | "select";
  required: boolean;
  options?: string[];
};

export type ServiceSummary = {
  id: number;
  code: string;
  name: string;
  category: ServiceCategory;
  department: ServiceDepartment;
  processing_time_days: number;
  // Lệ phí (VND), 0 = miễn phí.
  fee: number;
};

export type ServiceDetail = ServiceSummary & {
  description: string | null;
  // Giấy tờ / biểu mẫu cần nộp, các mục cách nhau bởi dấu chấm phẩy.
  requirements: string | null;
  form_fields: ServiceFormField[];
};

export type ServiceListParams = { q?: string; category_id?: string };

export const SERVICE_CATALOG_QUERY_KEY = ["service-catalog"] as const;

export async function fetchCategories(): Promise<ServiceCategory[]> {
  return [...SAMPLE_CATEGORIES];
}

// fetchServices lọc như API sẽ làm: q chứa trong tên hoặc mã (không phân biệt hoa thường), category_id khớp đúng,
// sắp xếp theo tên. Trả cùng dạng {data, meta} của mọi API danh sách.
export async function fetchServices({ q = "", category_id = "" }: ServiceListParams): Promise<{
  data: ServiceSummary[];
  meta: ListMeta;
}> {
  const needle = q.trim().toLocaleLowerCase("vi");
  const data = SAMPLE_SERVICES.filter(
    (s) =>
      (!needle || s.name.toLocaleLowerCase("vi").includes(needle) || s.code.toLocaleLowerCase("vi").includes(needle)) &&
      (!category_id || String(s.category.id) === category_id),
  ).sort((a, b) => a.name.localeCompare(b.name, "vi"));
  return { data, meta: { page: 1, size: data.length, total: data.length } };
}

// fetchService trả null khi không có dịch vụ (API sẽ trả 404).
export async function fetchService(id: number): Promise<ServiceDetail | null> {
  return SAMPLE_SERVICES.find((s) => s.id === id) ?? null;
}

const feeFormat = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND" });

export function formatFee(fee: number): string {
  return fee > 0 ? feeFormat.format(fee) : "Miễn phí";
}

// requirementItems tách chuỗi giấy tờ cần nộp thành từng mục để hiển thị dạng danh sách.
export function requirementItems(requirements: string | null): string[] {
  return (requirements ?? "")
    .split(";")
    .map((item) => item.trim().replace(/\.$/, ""))
    .filter(Boolean);
}
