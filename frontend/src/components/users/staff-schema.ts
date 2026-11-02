import { z } from "zod";

import { passwordSchema } from "@/lib/account-password";
import { STAFF_ROLES } from "@/lib/admin-roles";

// Khớp checkStaffProfile / normalizeStaffEmail ở backend; backend vẫn kiểm lại và chuẩn hóa SĐT.
// creating = false (sửa): email và mật khẩu không nhập nên bỏ qua kiểm tra. staff / manager phải có phòng ban.
function buildSchema(creating: boolean) {
  return z
    .object({
      email: z.string().trim(),
      full_name: z.string().trim().min(1, "Vui lòng nhập họ tên").max(255, "Họ tên tối đa 255 ký tự"),
      role: z.enum(STAFF_ROLES, "Vui lòng chọn vai trò"),
      department_id: z.string(),
      phone: z
        .string()
        .trim()
        .refine((v) => v === "" || /^[0+][0-9 .-]{7,19}$/.test(v), "Số điện thoại không hợp lệ"),
      address: z.string().trim().max(500, "Địa chỉ tối đa 500 ký tự"),
      password: z.string(),
      confirm_password: z.string(),
    })
    .superRefine((v, ctx) => {
      const fail = (path: string, message: string) => ctx.addIssue({ code: "custom", path: [path], message });
      if (v.role !== "super_admin" && !v.department_id) fail("department_id", "Chọn phòng ban");
      if (!creating) return;
      if (!z.email().safeParse(v.email).success || v.email.length > 255) fail("email", "Email không hợp lệ");
      const password = passwordSchema.safeParse(v.password);
      if (!password.success) fail("password", password.error.issues[0].message);
      if (v.password !== v.confirm_password) fail("confirm_password", "Nhập lại mật khẩu không khớp");
    });
}

export const createStaffSchema = buildSchema(true);
export const editStaffSchema = buildSchema(false);
export type StaffValues = z.infer<typeof createStaffSchema>;
export type StaffField = keyof StaffValues;
