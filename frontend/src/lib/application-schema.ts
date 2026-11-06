import { z } from "zod";

import type { ServiceFormField } from "@/lib/service-catalog";
import { runeCount } from "@/lib/text-length";

// Kiểm tra form nộp hồ sơ ở phía trình duyệt, dựng từ danh sách trường của dịch vụ. Khớp luật backend (backend vẫn kiểm
// lại và là nơi quyết định): bắt buộc, độ dài, khoảng số, giá trị chọn, email, SĐT, ngày; tệp: số lượng theo trường.

// Giới hạn tổng số tệp của một hồ sơ lấy từ API (lib/upload-limits).
const DEFAULT_TEXT_MAX = 255;
const DEFAULT_TEXTAREA_MAX = 2000;

// Giá trị form theo key trường: chuỗi (mọi kiểu trừ checkbox / file, số cũng giữ dạng chuỗi như ô nhập), boolean, danh sách tệp.
export type ApplyValue = string | boolean | File[];
export type ApplyValues = Record<string, ApplyValue>;

// Chuẩn hóa SĐT như backend (phone.Normalize): bỏ dấu cách / dấu chấm / gạch ngang, "00" -> "+", "+84" -> "0" +
// phần còn lại (bỏ đúng một số 0 đầu như "+84 0912...", không bỏ hết).
export function normalizePhone(v: string): string {
  let p = v.replace(/[ .-]/g, "");
  if (p.startsWith("00")) p = `+${p.slice(2)}`;
  if (p.startsWith("+84")) p = `0${p.slice(3).replace(/^0/, "")}`;
  return p;
}
const PHONE = /^(0[1-9][0-9]{6,13}|\+[1-9][0-9]{7,14})$/;
// Số dạng ô type=number trả về (kể cả ".5", "1e3"); số quá lớn thành Infinity được chặn riêng bằng Number.isFinite.
const NUMBER = /^-?(\d+(\.\d*)?|\.\d+)(e[-+]?\d+)?$/i;
const DATE = /^\d{4}-\d{2}-\d{2}$/;

// id của ô nhập: có tiền tố để key trường không trùng id phần tử khác trên trang.
export const applyInputId = (key: string) => `apply-${key}`;

function isValidDate(v: string): boolean {
  if (!DATE.test(v)) return false;
  const d = new Date(`${v}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === v;
}

// Số ký tự tối đa của ô text / textarea: max_length của trường, không có thì mặc định như server.
export const textMaxLength = (f: ServiceFormField) =>
  f.max_length ?? (f.type === "textarea" ? DEFAULT_TEXTAREA_MAX : DEFAULT_TEXT_MAX);

// Trả thông báo lỗi của một giá trị chuỗi đã có nội dung, hoặc null nếu hợp lệ.
function textError(f: ServiceFormField, v: string): string | null {
  switch (f.type) {
    case "number": {
      const n = Number(v);
      // Infinity bị JSON.stringify ghi thành null, server hiểu là ô trống: chặn ở đây thay vì để mất giá trị.
      if (!NUMBER.test(v) || !Number.isFinite(n)) return "Vui lòng nhập một số hợp lệ";
      if (f.min !== undefined && n < f.min) return `Giá trị tối thiểu là ${f.min}`;
      if (f.max !== undefined && n > f.max) return `Giá trị tối đa là ${f.max}`;
      return null;
    }
    case "date":
      return isValidDate(v) ? null : "Ngày không hợp lệ";
    case "select":
      return f.options?.includes(v) ? null : "Giá trị đã chọn không hợp lệ";
    case "email":
      return z.email().safeParse(v).success ? null : "Email không hợp lệ";
    case "phone":
      return PHONE.test(normalizePhone(v)) ? null : "Số điện thoại không hợp lệ";
    default: {
      // Server trim rồi đếm theo ký tự Unicode (rune), không phải đơn vị UTF-16 như maxLength của ô nhập.
      const max = textMaxLength(f);
      return runeCount(v) > max ? `Tối đa ${max} ký tự` : null;
    }
  }
}

function fieldSchema(f: ServiceFormField): z.ZodType {
  if (f.type === "checkbox") {
    return z.boolean().refine((v) => !f.required || v, "Vui lòng tích chọn ô này");
  }
  if (f.type === "file") {
    return z.array(z.custom<File>()).superRefine((files, ctx) => {
      if (f.required && files.length === 0)
        ctx.addIssue({ code: "custom", message: "Vui lòng tải lên ít nhất một tệp" });
      if (!f.multiple && files.length > 1) ctx.addIssue({ code: "custom", message: "Trường này chỉ nhận một tệp" });
    });
  }
  return z
    .string()
    .trim()
    .superRefine((v, ctx) => {
      const message = v === "" ? (f.required ? requiredMessage(f) : null) : textError(f, v);
      if (message) ctx.addIssue({ code: "custom", message });
    });
}

const requiredMessage = (f: ServiceFormField) =>
  f.type === "select" ? "Vui lòng chọn một giá trị" : "Vui lòng nhập thông tin này";

export function buildApplySchema(fields: readonly ServiceFormField[]) {
  return z.object(Object.fromEntries(fields.map((f) => [f.key, fieldSchema(f)])));
}

// Giá trị ban đầu của form; previous là nội dung đang nhập trước khi dịch vụ được tải lại (409 stale_update): giữ lại
// những ô còn tồn tại với cùng kiểu dữ liệu, ô select chỉ giữ khi giá trị vẫn nằm trong danh sách lựa chọn mới.
export function buildApplyDefaults(fields: readonly ServiceFormField[], previous?: ApplyValues): ApplyValues {
  const values: ApplyValues = {};
  for (const f of fields) {
    const empty: ApplyValue = f.type === "checkbox" ? false : f.type === "file" ? [] : "";
    const old = previous?.[f.key];
    const sameKind = old !== undefined && typeof old === typeof empty && Array.isArray(old) === Array.isArray(empty);
    const keep = sameKind && (f.type !== "select" || (typeof old === "string" && (f.options?.includes(old) ?? false)));
    values[f.key] = keep ? old : empty;
  }
  return values;
}
