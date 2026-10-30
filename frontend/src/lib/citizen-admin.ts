import { parseAccountStatus } from "@/lib/account-status";
import { api, apiRequest, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";

export type AdminCitizen = components["schemas"]["dto.AdminCitizenResponse"];
export type AdminCitizenDetail = components["schemas"]["dto.AdminCitizenDetailResponse"];
export type CitizenCreateInput = Required<
  Pick<
    components["schemas"]["dto.RegisterCitizenRequest"],
    | "citizen_id_number"
    | "password"
    | "full_name"
    | "date_of_birth"
    | "gender"
    | "permanent_address"
    | "phone"
    | "email"
  >
> & { address?: string };
// PUT thay toàn bộ hồ sơ (không có CCCD / mật khẩu); gửi kèm updated_at đã đọc: sửa ở nơi khác sau lúc đọc thì API trả 409.
export type CitizenUpdateInput = Required<
  Pick<
    components["schemas"]["dto.UpdateCitizenRequest"],
    "full_name" | "date_of_birth" | "gender" | "permanent_address" | "phone" | "email" | "updated_at"
  >
> & { address: string | null };

export const CITIZEN_ADMIN_QUERY_KEY = ["admin", "citizens"] as const;

export async function fetchAdminCitizens(
  params: Record<string, string>,
): Promise<{ rows: AdminCitizen[]; meta: ListMeta }> {
  const query = {
    page: Number(params.page),
    size: Number(params.size),
    q: params.q || undefined,
    status: parseAccountStatus(params.status),
  };
  const data = await apiRequest(
    () => api.GET("/admin/citizens", { params: { query } }),
    "Không tải được danh sách công dân.",
  );
  return {
    rows: data.data ?? [],
    meta: { page: data.meta?.page ?? query.page, size: data.meta?.size ?? query.size, total: data.meta?.total ?? 0 },
  };
}

export function fetchAdminCitizen(id: number): Promise<AdminCitizenDetail> {
  return apiRequest(() => api.GET("/admin/citizens/{id}", { params: { path: { id } } }), "Không tải được công dân.");
}

// Tài khoản tạo ra bắt buộc đổi mật khẩu ở lần đăng nhập đầu.
export function createAdminCitizen(body: CitizenCreateInput): Promise<AdminCitizen> {
  return apiRequest(() => api.POST("/admin/citizens", { body }), "Chưa tạo được tài khoản công dân.");
}

export function updateAdminCitizen(id: number, body: CitizenUpdateInput): Promise<AdminCitizen> {
  return apiRequest(
    () => api.PUT("/admin/citizens/{id}", { params: { path: { id } }, body }),
    "Chưa lưu được hồ sơ công dân.",
  );
}

export async function setCitizenLocked(id: number, locked: boolean): Promise<void> {
  const params = { params: { path: { id } } };
  await apiRequest(
    () => (locked ? api.PATCH("/admin/citizens/{id}/lock", params) : api.PATCH("/admin/citizens/{id}/unlock", params)),
    locked ? "Chưa khóa được tài khoản." : "Chưa mở khóa được tài khoản.",
  );
}

// Cấp lại mật khẩu: công dân phải đổi ở lần đăng nhập sau, mọi phiên đăng nhập cũ bị thu hồi.
export async function resetCitizenPassword(id: number, password: string): Promise<void> {
  await apiRequest(
    () => api.PATCH("/admin/citizens/{id}/password", { params: { path: { id } }, body: { password } }),
    "Chưa cấp lại được mật khẩu.",
  );
}

// Trả 409 khi công dân còn hồ sơ chưa trả kết quả.
export async function deleteAdminCitizen(id: number): Promise<void> {
  await apiRequest(
    () => api.DELETE("/admin/citizens/{id}", { params: { path: { id } } }),
    "Chưa xóa được tài khoản công dân.",
  );
}
