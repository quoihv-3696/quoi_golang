import { api, apiRequest, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

export type ServiceType = components["schemas"]["dto.ServiceTypeResponse"];
export type ServiceTypeSummary = components["schemas"]["dto.ServiceTypeSummary"];
export type ServiceAssignee = components["schemas"]["dto.ServiceAssigneeResponse"];
export type FormField = components["schemas"]["formschema.Field"];
export type ServiceTypeInput = Required<
  Pick<
    components["schemas"]["dto.ServiceTypeRequest"],
    "category_id" | "code" | "department_id" | "fee" | "form_fields" | "is_active" | "name" | "processing_time_days"
  >
> & { description: string | null; requirements: string | null };
// Sửa phải gửi kèm updated_at đã đọc: dịch vụ bị sửa ở nơi khác sau lúc đọc thì API trả 409.
export type ServiceTypeUpdate = ServiceTypeInput & { updated_at: string };

export const SERVICE_TYPES_QUERY_KEY = ["admin", "service-types"] as const;

const toNumber = (raw: string | undefined) => (raw && Number.isInteger(Number(raw)) ? Number(raw) : undefined);

export async function fetchServiceTypes(
  params: Record<string, string>,
): Promise<{ rows: ServiceTypeSummary[]; meta: ListMeta }> {
  const query = {
    page: Number(params.page),
    size: Number(params.size),
    q: params.q || undefined,
    category_id: toNumber(params.category_id),
    department_id: toNumber(params.department_id),
    is_active: params.is_active === "true" ? true : params.is_active === "false" ? false : undefined,
  };
  const data = await apiRequest(
    () => api.GET("/admin/service-types", { params: { query } }),
    "Không tải được danh sách dịch vụ.",
  );
  return {
    rows: data.data ?? [],
    meta: { page: data.meta?.page ?? query.page, size: data.meta?.size ?? query.size, total: data.meta?.total ?? 0 },
  };
}

export function fetchServiceType(id: number): Promise<ServiceType> {
  return apiRequest(
    () => api.GET("/admin/service-types/{id}", { params: { path: { id } } }),
    "Không tải được dịch vụ.",
  );
}

export function createServiceType(body: ServiceTypeInput): Promise<ServiceType> {
  return apiRequest(() => api.POST("/admin/service-types", { body }), "Chưa tạo được dịch vụ.");
}

// Đổi phòng ban tiếp nhận thì API bỏ toàn bộ cán bộ phụ trách cũ.
export function updateServiceType(id: number, body: ServiceTypeUpdate): Promise<ServiceType> {
  return apiRequest(
    () => api.PUT("/admin/service-types/{id}", { params: { path: { id } }, body }),
    "Chưa lưu được dịch vụ.",
  );
}

// Trả 409 khi dịch vụ còn hồ sơ chưa trả kết quả.
export async function deleteServiceType(id: number): Promise<void> {
  await apiRequest(
    () => api.DELETE("/admin/service-types/{id}", { params: { path: { id } } }),
    "Chưa xóa được dịch vụ.",
  );
}

export async function fetchServiceAssignees(id: number): Promise<ServiceAssignee[]> {
  const data = await apiRequest(
    () => api.GET("/admin/service-types/{id}/assignees", { params: { path: { id } } }),
    "Không tải được danh sách cán bộ phụ trách.",
  );
  return data.data ?? [];
}

export async function addServiceAssignee(id: number, staffAccountId: number): Promise<void> {
  await apiRequest(
    () =>
      api.POST("/admin/service-types/{id}/assignees", {
        params: { path: { id } },
        body: { staff_account_id: staffAccountId },
      }),
    "Chưa thêm được cán bộ phụ trách.",
  );
}

export async function removeServiceAssignee(id: number, staffAccountId: number): Promise<void> {
  await apiRequest(
    () =>
      api.DELETE("/admin/service-types/{id}/assignees/{staffAccountId}", {
        params: { path: { id, staffAccountId } },
      }),
    "Chưa bỏ được cán bộ phụ trách.",
  );
}

const vnd = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND" });

export function formatFee(fee: number | undefined): string {
  return fee ? vnd.format(fee) : "Miễn phí";
}
