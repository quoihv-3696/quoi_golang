import type { FieldValues, Path, UseFormReturn } from "react-hook-form";

import { ApiError, isStaleUpdate } from "@/lib/api-client";

// Gắn lỗi theo từng ô của API (422 / 409 trùng email, SĐT…) vào đúng input; trả true nếu có ít nhất một ô khớp.
export function applyFieldErrors<T extends FieldValues>(
  form: UseFormReturn<T>,
  err: unknown,
  names: readonly Path<T>[],
): boolean {
  const fields = err instanceof ApiError ? err.fields : {};
  const known = names.filter((name) => fields[name]);
  for (const name of known) form.setError(name, { message: fields[name] });
  return known.length > 0;
}

// Mô tả kèm toast khi lưu bị 409 stale_update ("bị sửa ở nơi khác"): dữ liệu được tải lại, form dựng lại từ bản mới nhất.
// Các lỗi khác (kể cả 409 vi phạm quy tắc nghiệp vụ) không có mô tả: form và nội dung người dùng đã nhập được giữ nguyên.
export function staleDescription(err: unknown): string | undefined {
  return isStaleUpdate(err)
    ? "Đã tải lại dữ liệu mới nhất; các thay đổi chưa lưu của bạn bị bỏ, vui lòng sửa lại."
    : undefined;
}
