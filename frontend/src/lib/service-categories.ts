import { api, apiRequest } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

export type ServiceCategory = components["schemas"]["dto.ServiceCategoryResponse"];
export type ServiceCategoryInput = { code: string; name: string; description: string | null; sort_order: number };
// Sửa phải gửi kèm updated_at đã đọc (khóa lạc quan): nhóm bị sửa ở nơi khác sau lúc đọc thì API trả 409.
export type ServiceCategoryUpdate = ServiceCategoryInput & { updated_at: string };

export const SERVICE_CATEGORIES_QUERY_KEY = ["admin", "service-categories"] as const;

// Danh sách nhóm không phân trang (API xếp theo sort_order, name); manager cũng đọc được để lọc.
export async function fetchServiceCategories(): Promise<ServiceCategory[]> {
  const data = await apiRequest(() => api.GET("/admin/service-categories"), "Không tải được danh sách nhóm dịch vụ.");
  return data.data ?? [];
}

export function createServiceCategory(body: ServiceCategoryInput): Promise<ServiceCategory> {
  return apiRequest(() => api.POST("/admin/service-categories", { body }), "Chưa tạo được nhóm dịch vụ.");
}

export function updateServiceCategory(id: number, body: ServiceCategoryUpdate): Promise<ServiceCategory> {
  return apiRequest(
    () => api.PUT("/admin/service-categories/{id}", { params: { path: { id } }, body }),
    "Chưa lưu được nhóm dịch vụ.",
  );
}

// Trả 409 khi nhóm còn dịch vụ.
export async function deleteServiceCategory(id: number): Promise<void> {
  await apiRequest(
    () => api.DELETE("/admin/service-categories/{id}", { params: { path: { id } } }),
    "Chưa xóa được nhóm dịch vụ.",
  );
}
