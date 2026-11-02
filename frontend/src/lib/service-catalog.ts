import { api, apiRequest, ApiError, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

// Danh mục dịch vụ công cho trang công dân, đọc từ API công khai (không cần đăng nhập):
// GET /api/service-categories, /api/services, /api/services/:id. Mọi trường DTO đều tùy chọn trong api-types nên
// các hàm fetch chuẩn hóa về kiểu đầy đủ dưới đây.

type Schemas = components["schemas"];
type RawSummary = Schemas["dto.PublicServiceSummary"];
type RawDetail = Schemas["dto.PublicServiceDetail"];
type RawField = Schemas["dto.PublicFormField"];

export type ServiceCategory = { id: number; name: string; description: string | null };
export type ServiceDepartment = { name: string; address: string | null };
export type ServiceFieldType = NonNullable<RawField["type"]>;
export type ServiceFormField = {
  key: string;
  label: string;
  type: ServiceFieldType;
  required: boolean;
  help?: string;
  options?: string[];
  multiple: boolean;
  // Giới hạn do cán bộ cấu hình: độ dài tối đa (text / textarea), khoảng giá trị (number).
  max_length?: number;
  min?: number;
  max?: number;
};

export type ServiceSummary = {
  id: number;
  code: string;
  name: string;
  category: { id: number; name: string };
  department: ServiceDepartment;
  processing_time_days: number;
  // Lệ phí (VND), 0 = miễn phí.
  fee: number;
};

export type ServiceDetail = ServiceSummary & {
  description: string | null;
  // Ghi chú tự do của cán bộ (không còn là danh sách giấy tờ).
  requirements: string | null;
  // Phiên bản biểu mẫu lúc tải (gửi kèm khi nộp để server phát hiện biểu mẫu đã đổi).
  updated_at: string;
  // Chỉ các trường đang dùng; trường kiểu "file" là giấy tờ cần nộp.
  form_fields: ServiceFormField[];
};

export type ServiceListParams = { q?: string; category_id?: string };

export const SERVICE_CATALOG_QUERY_KEY = ["service-catalog"] as const;

function toSummary(s: RawSummary): ServiceSummary {
  return {
    id: s.id ?? 0,
    code: s.code ?? "",
    name: s.name ?? "",
    category: { id: s.category?.id ?? 0, name: s.category?.name ?? "" },
    department: { name: s.department?.name ?? "", address: s.department?.address ?? null },
    processing_time_days: s.processing_time_days ?? 0,
    fee: s.fee ?? 0,
  };
}

function toField(f: RawField): ServiceFormField {
  return {
    key: f.key ?? "",
    label: f.label ?? "",
    type: f.type ?? "text",
    required: f.required ?? false,
    help: f.help || undefined,
    options: f.options?.length ? f.options : undefined,
    multiple: f.multiple ?? false,
    max_length: f.max_length || undefined,
    min: f.min,
    max: f.max,
  };
}

function toDetail(d: RawDetail): ServiceDetail {
  return {
    ...toSummary(d),
    description: d.description ?? null,
    requirements: d.requirements?.trim() || null,
    updated_at: d.updated_at ?? "",
    form_fields: (d.form_fields ?? []).map(toField),
  };
}

export async function fetchCategories(): Promise<ServiceCategory[]> {
  const body = await apiRequest(() => api.GET("/service-categories"), "Không tải được nhóm dịch vụ.");
  return (body.data ?? []).map((c) => ({ id: c.id ?? 0, name: c.name ?? "", description: c.description ?? null }));
}

const PAGE_SIZE = 100;
const MAX_PAGES = 10;

// fetchServices: API tìm q theo tên / mã không phân biệt hoa thường và dấu, lọc theo category_id, sắp theo tên.
export async function fetchServices({ q = "", category_id = "" }: ServiceListParams): Promise<{
  data: ServiceSummary[];
  meta: ListMeta;
}> {
  const query: { q?: string; category_id?: number } = {};
  if (q.trim()) query.q = q.trim();
  if (category_id) query.category_id = Number(category_id);
  // Trang chủ nhóm toàn bộ kết quả theo nhóm, không phân trang trên giao diện: đọc lần lượt từng trang (size tối đa 100
  // của API) tới khi đủ total, tối đa MAX_PAGES trang để danh mục bất thường không làm treo trang.
  const data: ServiceSummary[] = [];
  let total = 0;
  for (let page = 1; page <= MAX_PAGES; page++) {
    const body = await apiRequest(
      () => api.GET("/services", { params: { query: { ...query, page, size: PAGE_SIZE } } }),
      "Không tải được danh sách dịch vụ.",
    );
    const rows = body.data ?? [];
    data.push(...rows.map(toSummary));
    total = body.meta?.total ?? data.length;
    if (rows.length === 0 || data.length >= total) break;
  }
  return { data, meta: { page: 1, size: data.length, total } };
}

// fetchService trả null khi không có dịch vụ (API trả 404: không tồn tại, đã tắt hoặc đã xóa).
export async function fetchService(id: number): Promise<ServiceDetail | null> {
  try {
    const body = await apiRequest(
      () => api.GET("/services/{id}", { params: { path: { id } } }),
      "Không tải được dịch vụ.",
    );
    return toDetail(body);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
}

const feeFormat = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND" });

export function formatFee(fee: number): string {
  return fee > 0 ? feeFormat.format(fee) : "Miễn phí";
}

const FIELD_TYPE_LABELS: Record<ServiceFieldType, string> = {
  text: "Văn bản ngắn",
  textarea: "Văn bản dài",
  number: "Số",
  date: "Ngày",
  select: "Chọn một giá trị",
  checkbox: "Hộp chọn",
  email: "Email",
  phone: "Số điện thoại",
  file: "Tệp đính kèm",
};

export function fieldTypeLabel(type: ServiceFieldType): string {
  return FIELD_TYPE_LABELS[type];
}
