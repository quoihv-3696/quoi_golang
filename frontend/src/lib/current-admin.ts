import { api, apiErrorMessage } from "@/lib/api-client";
import { isStaffRole, type StaffRole } from "@/lib/admin-roles";
import type { components } from "@/lib/api-types";

// Dữ liệu GET /api/admin/me (dto.StaffResponse).
export type CurrentAdmin = {
  id: number;
  full_name: string;
  email: string;
  role: StaffRole;
  department: { id: number; name: string } | null;
  must_change_password: boolean;
};

export class UnauthenticatedError extends Error {
  constructor() {
    super("Phiên đăng nhập không hợp lệ");
  }
}

// Swagger không đánh dấu trường bắt buộc nên kiểu sinh ra đều optional: kiểm lại ở đây một lần.
export function toCurrentAdmin(staff: components["schemas"]["dto.StaffResponse"] | undefined): CurrentAdmin {
  if (!staff?.id || !staff.email || !isStaffRole(staff.role)) {
    throw new Error("Dữ liệu tài khoản không hợp lệ.");
  }
  return {
    id: staff.id,
    full_name: staff.full_name ?? "",
    email: staff.email,
    role: staff.role,
    department: staff.department?.id ? { id: staff.department.id, name: staff.department.name ?? "" } : null,
    must_change_password: staff.must_change_password ?? false,
  };
}

// Lấy tài khoản đang đăng nhập. Chỉ 401 mới là hết phiên (đưa về /login); lỗi khác (khóa, 5xx, mạng) để người dùng thử lại.
export async function fetchCurrentAdmin(): Promise<CurrentAdmin> {
  let result;
  try {
    result = await api.GET("/admin/me");
  } catch {
    throw new Error("Không kết nối được máy chủ. Vui lòng thử lại.");
  }
  const { data, error, response } = result;
  if (response.status === 401) throw new UnauthenticatedError();
  if (!data) throw new Error(apiErrorMessage(error, `Không tải được thông tin tài khoản (HTTP ${response.status}).`));
  return toCurrentAdmin(data);
}
