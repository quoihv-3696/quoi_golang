import { z } from "zod";

// Khớp quy tắc mật khẩu của backend: tối thiểu 8 ký tự, tối đa 72 byte (giới hạn của bcrypt).
export const PASSWORD_HINT = "8 ký tự trở lên, tối đa 72 byte.";

export const passwordSchema = z
  .string()
  .refine((v) => [...v].length >= 8, "Mật khẩu tối thiểu 8 ký tự")
  .refine((v) => new TextEncoder().encode(v).length <= 72, "Mật khẩu tối đa 72 byte");
