import { z } from "zod";

// Khớp quy tắc mật khẩu của backend: tối thiểu 8 ký tự, tối đa 72 byte (giới hạn của bcrypt).
export const PASSWORD_HINT = "8 ký tự trở lên, tối đa 72 byte.";

export const passwordSchema = z
  .string()
  .refine((v) => [...v].length >= 8, "Mật khẩu tối thiểu 8 ký tự")
  .refine((v) => new TextEncoder().encode(v).length <= 72, "Mật khẩu tối đa 72 byte");

// Chữ hoa, chữ thường, chữ số, ký tự đặc biệt — bỏ các ký tự dễ đọc nhầm (0/O, 1/l/I, |) vì người nhận phải gõ lại mật
// khẩu tạm; ký tự đặc biệt chỉ lấy loại gõ được trên mọi bàn phím và không bị app chat biến thành định dạng (* _ ~ `) hay
// dễ lẫn khi copy (dấu nháy, \, khoảng trắng).
const PASSWORD_CHARSETS = ["ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnpqrstuvwxyz", "23456789", "!@#$%&?+=-"];
const PASSWORD_CHARS = PASSWORD_CHARSETS.join("");

// Sinh mật khẩu tạm ngẫu nhiên bằng crypto.getRandomValues (không dùng Math.random), có đủ chữ hoa, chữ thường, số và
// ký tự đặc biệt. 12 ký tự trên bảng 66 ký tự ≈ 72 bit, thừa so với quy tắc ≥ 8 ký tự của backend.
export function generatePassword(length = 12): string {
  for (;;) {
    const values = crypto.getRandomValues(new Uint32Array(length));
    const password = Array.from(values, (v) => PASSWORD_CHARS[v % PASSWORD_CHARS.length]).join("");
    if (PASSWORD_CHARSETS.every((set) => [...password].some((c) => set.includes(c)))) return password;
  }
}
