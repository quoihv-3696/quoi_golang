import { isStaffRole, type StaffRole } from "@/lib/admin-roles";

// Role giả lập để xem layout khi API đăng nhập (phase 05) chưa có.
// Chỉ có hiệu lực với `pnpm dev`: bản build production thay NODE_ENV bằng "production"
// nên nhánh này bị loại bỏ, không thể dùng để vượt qua đăng nhập.
export function devRole(): StaffRole | null {
  if (process.env.NODE_ENV !== "development") return null;
  const role = process.env.NEXT_PUBLIC_DEV_ROLE;
  return isStaffRole(role) ? role : null;
}
