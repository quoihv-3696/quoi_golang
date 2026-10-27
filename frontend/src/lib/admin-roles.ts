// Vai trò tài khoản cán bộ, khớp với models.StaffRole ở backend.
export const STAFF_ROLES = ["staff", "manager", "super_admin"] as const;

export type StaffRole = (typeof STAFF_ROLES)[number];

export const STAFF_ROLE_LABELS: Record<StaffRole, string> = {
  staff: "Cán bộ",
  manager: "Quản lý",
  super_admin: "Quản trị hệ thống",
};

export function isStaffRole(value: unknown): value is StaffRole {
  return typeof value === "string" && (STAFF_ROLES as readonly string[]).includes(value);
}
