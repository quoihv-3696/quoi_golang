import { z } from "zod";

// Khớp validateServiceType ở backend; backend vẫn kiểm lại (kể cả trùng mã → 409 ở ô code).
const wholeNumber = (label: string, min: number, max: number) =>
  z
    .string()
    .trim()
    .refine((v) => /^\d+$/.test(v) && Number(v) >= min && Number(v) <= max, `${label} phải từ ${min} đến ${max}`);

export const serviceTypeSchema = z.object({
  code: z
    .string()
    .trim()
    .regex(/^[A-Za-z0-9_-]{1,50}$/, "Mã tối đa 50 ký tự, chỉ gồm chữ không dấu, số, - và _"),
  name: z.string().trim().min(1, "Vui lòng nhập tên dịch vụ").max(255, "Tên tối đa 255 ký tự"),
  category_id: z.string({ error: "Chọn nhóm dịch vụ" }).min(1, "Chọn nhóm dịch vụ"),
  department_id: z.string({ error: "Chọn phòng ban tiếp nhận" }).min(1, "Chọn phòng ban tiếp nhận"),
  processing_time_days: wholeNumber("Thời hạn xử lý (ngày)", 1, 365),
  fee: wholeNumber("Lệ phí (đồng)", 0, 1_000_000_000),
  is_active: z.boolean(),
  description: z.string().trim().max(5000, "Mô tả tối đa 5000 ký tự"),
  requirements: z.string().trim().max(5000, "Ghi chú tối đa 5000 ký tự"),
});

export type ServiceTypeValues = z.infer<typeof serviceTypeSchema>;

// Các ô của form chính; khóa lỗi khác (form_fields[...]) thuộc editor trường thông tin.
export const SERVICE_TYPE_FIELD_NAMES = [
  "code",
  "name",
  "category_id",
  "department_id",
  "processing_time_days",
  "fee",
  "description",
  "requirements",
] as const;
