import { parseAccountStatus } from "@/lib/account-status";
import { api, apiRequest, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import { isStaffRole, type StaffRole } from "@/lib/admin-roles";

export type AdminStaff = components["schemas"]["dto.AdminStaffAccountResponse"];
export type StaffProfileInput = {
  full_name: string;
  role: StaffRole;
  phone: string | null;
  address: string | null;
  // Bắt buộc với staff / manager, null với super_admin.
  department_id: number | null;
};
export type StaffCreateInput = StaffProfileInput & { email: string; password: string };
// PUT thay toàn bộ (email không đổi được); gửi kèm updated_at đã đọc: sửa ở nơi khác sau lúc đọc thì API trả 409.
export type StaffUpdateInput = StaffProfileInput & { updated_at: string };

export const STAFF_ADMIN_QUERY_KEY = ["admin", "staff-accounts"] as const;

const toNumber = (raw: string | undefined) => (raw && Number.isInteger(Number(raw)) ? Number(raw) : undefined);

export async function fetchAdminStaffList(
  params: Record<string, string>,
): Promise<{ rows: AdminStaff[]; meta: ListMeta }> {
  const query = {
    page: Number(params.page),
    size: Number(params.size),
    q: params.q || undefined,
    role: isStaffRole(params.role) ? params.role : undefined,
    status: parseAccountStatus(params.status),
    department_id: toNumber(params.department_id),
  };
  const data = await apiRequest(
    () => api.GET("/admin/staff-accounts", { params: { query } }),
    "Không tải được danh sách cán bộ.",
  );
  return {
    rows: data.data ?? [],
    meta: { page: data.meta?.page ?? query.page, size: data.meta?.size ?? query.size, total: data.meta?.total ?? 0 },
  };
}

export function fetchAdminStaff(id: number): Promise<AdminStaff> {
  return apiRequest(
    () => api.GET("/admin/staff-accounts/{id}", { params: { path: { id } } }),
    "Không tải được cán bộ.",
  );
}

// Tài khoản tạo ra bắt buộc đổi mật khẩu ở lần đăng nhập đầu.
export function createAdminStaff(body: StaffCreateInput): Promise<AdminStaff> {
  return apiRequest(() => api.POST("/admin/staff-accounts", { body }), "Chưa tạo được tài khoản cán bộ.");
}

export function updateAdminStaff(id: number, body: StaffUpdateInput): Promise<AdminStaff> {
  return apiRequest(
    () => api.PUT("/admin/staff-accounts/{id}", { params: { path: { id } }, body }),
    "Chưa lưu được tài khoản cán bộ.",
  );
}

// Khóa: 422 khi tự khóa mình, 409 khi là super admin cuối cùng.
export async function setStaffLocked(id: number, locked: boolean): Promise<void> {
  const params = { params: { path: { id } } };
  await apiRequest(
    () =>
      locked
        ? api.PATCH("/admin/staff-accounts/{id}/lock", params)
        : api.PATCH("/admin/staff-accounts/{id}/unlock", params),
    locked ? "Chưa khóa được tài khoản." : "Chưa mở khóa được tài khoản.",
  );
}

export async function resetStaffPassword(id: number, password: string): Promise<void> {
  await apiRequest(
    () => api.PATCH("/admin/staff-accounts/{id}/password", { params: { path: { id } }, body: { password } }),
    "Chưa cấp lại được mật khẩu.",
  );
}

// Trả 422 khi tự xóa mình, 409 khi đang giữ hồ sơ chưa trả kết quả hoặc là super admin cuối cùng.
export async function deleteAdminStaff(id: number): Promise<void> {
  await apiRequest(
    () => api.DELETE("/admin/staff-accounts/{id}", { params: { path: { id } } }),
    "Chưa xóa được tài khoản cán bộ.",
  );
}
