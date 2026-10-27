import { STAFF_ROLE_LABELS, type StaffRole } from "@/lib/admin-roles";
import { devRole } from "@/lib/dev-session";

// Dữ liệu GET /api/admin/me theo contract phase 05.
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

// Lấy tài khoản đang đăng nhập. Chỉ 401 mới là hết phiên (đưa về /login); lỗi khác để người dùng thử lại.
// Phase 05 thay bằng api.GET("/admin/me") khi endpoint có trong Swagger.
export async function fetchCurrentAdmin(): Promise<CurrentAdmin> {
  const role = devRole();
  if (role) return devAdmin(role);

  let res: Response;
  try {
    res = await fetch("/api/admin/me", { credentials: "include" });
  } catch {
    throw new Error("Không kết nối được máy chủ. Vui lòng thử lại.");
  }
  if (res.status === 401) throw new UnauthenticatedError();
  if (!res.ok) throw new Error(`Không tải được thông tin tài khoản (HTTP ${res.status}).`);
  return (await res.json()) as CurrentAdmin;
}

function devAdmin(role: StaffRole): CurrentAdmin {
  return {
    id: 0,
    full_name: `Dev ${STAFF_ROLE_LABELS[role]}`,
    email: `${role}@dev.local`,
    role,
    department: role === "super_admin" ? null : { id: 0, name: "Phòng ban dev" },
    must_change_password: false,
  };
}
