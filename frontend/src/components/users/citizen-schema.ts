import { z } from "zod";

import { passwordSchema } from "@/lib/account-password";

export const GENDER_OPTIONS = [
  { value: "male", label: "Nam" },
  { value: "female", label: "Nữ" },
  { value: "other", label: "Khác" },
] as const;

// Ngày hôm nay dạng YYYY-MM-DD theo giờ máy người dùng (chặn ngày sinh ở tương lai trước khi gửi).
export const today = () => new Intl.DateTimeFormat("en-CA").format(new Date());

// Khớp validateRegister / validateCitizenProfile ở backend; backend vẫn kiểm lại và chuẩn hóa SĐT (+84, khoảng trắng...).
// creating = false (sửa hồ sơ): CCCD và mật khẩu không nhập nên bỏ qua kiểm tra.
function buildSchema(creating: boolean) {
  return z
    .object({
      citizen_id_number: z.string().trim(),
      full_name: z.string().trim().min(1, "Vui lòng nhập họ tên").max(255, "Họ tên quá dài"),
      date_of_birth: z
        .string()
        .min(1, "Vui lòng chọn ngày sinh")
        .refine((v) => v >= "1900-01-01" && v <= today(), "Ngày sinh không hợp lệ"),
      gender: z.enum(["male", "female", "other"], "Vui lòng chọn giới tính"),
      phone: z
        .string()
        .trim()
        .regex(/^[0+][0-9 .-]{7,19}$/, "Số điện thoại không hợp lệ"),
      email: z.string().trim().pipe(z.email("Email không hợp lệ")),
      permanent_address: z.string().trim().min(1, "Vui lòng nhập địa chỉ thường trú").max(500, "Địa chỉ quá dài"),
      address: z.string().trim().max(500, "Địa chỉ quá dài"),
      password: z.string(),
      confirm_password: z.string(),
    })
    .superRefine((v, ctx) => {
      if (!creating) return;
      if (!/^\d{12}$/.test(v.citizen_id_number)) {
        ctx.addIssue({ code: "custom", path: ["citizen_id_number"], message: "Số CCCD gồm đúng 12 chữ số" });
      }
      const password = passwordSchema.safeParse(v.password);
      if (!password.success)
        ctx.addIssue({ code: "custom", path: ["password"], message: password.error.issues[0].message });
      if (v.password !== v.confirm_password) {
        ctx.addIssue({ code: "custom", path: ["confirm_password"], message: "Nhập lại mật khẩu không khớp" });
      }
    });
}

export const createCitizenSchema = buildSchema(true);
export const editCitizenSchema = buildSchema(false);
export type CitizenValues = z.infer<typeof createCitizenSchema>;
export type CitizenField = keyof CitizenValues;
