import type { FormField } from "@/lib/service-types";

export const FIELD_TYPES = [
  "text",
  "textarea",
  "number",
  "date",
  "select",
  "checkbox",
  "email",
  "phone",
  "file",
] as const;
export type FieldType = (typeof FIELD_TYPES)[number];

export const FIELD_TYPE_LABELS: Record<FieldType, string> = {
  text: "Văn bản ngắn",
  textarea: "Văn bản dài",
  number: "Số",
  date: "Ngày",
  select: "Lựa chọn",
  checkbox: "Hộp kiểm",
  email: "Email",
  phone: "Số điện thoại",
  file: "Tệp đính kèm",
};

export const MAX_FORM_FIELDS = 20;
export const MAX_TEXT_LENGTH = 5000; // khớp maxTextLength của backend formschema

// Dòng của editor: mọi giá trị là chuỗi / boolean để gắn thẳng vào ô nhập; uid chỉ làm React key (key của trường có thể sửa).
export type FieldRow = {
  uid: number;
  key: string;
  label: string;
  type: FieldType;
  required: boolean;
  active: boolean;
  help: string;
  // Mỗi dòng một lựa chọn (chỉ select).
  optionsText: string;
  maxLength: string;
  min: string;
  max: string;
  multiple: boolean;
};

let seq = 0;

export function newRow(): FieldRow {
  seq += 1;
  return {
    uid: seq,
    key: "",
    label: "",
    type: "text",
    required: false,
    active: true,
    help: "",
    optionsText: "",
    maxLength: "",
    min: "",
    max: "",
    multiple: false,
  };
}

function isFieldType(value: unknown): value is FieldType {
  return (FIELD_TYPES as readonly unknown[]).includes(value);
}

export function rowFromField(field: FormField): FieldRow {
  return {
    ...newRow(),
    key: field.key ?? "",
    label: field.label ?? "",
    type: isFieldType(field.type) ? field.type : "text",
    required: field.required ?? false,
    active: field.active ?? true,
    help: field.help ?? "",
    optionsText: (field.options ?? []).join("\n"),
    maxLength: field.max_length === undefined ? "" : String(field.max_length),
    min: field.min === undefined ? "" : String(field.min),
    max: field.max === undefined ? "" : String(field.max),
    multiple: field.multiple ?? false,
  };
}

// Đổi loại thì bỏ ràng buộc không còn hợp lệ với loại mới (API từ chối ràng buộc sai loại).
export function changeRowType(row: FieldRow, type: FieldType): FieldRow {
  const cleared = newRow();
  return {
    ...row,
    type,
    optionsText: type === "select" ? row.optionsText : cleared.optionsText,
    maxLength: type === "text" || type === "textarea" ? row.maxLength : cleared.maxLength,
    min: type === "number" ? row.min : cleared.min,
    max: type === "number" ? row.max : cleared.max,
    multiple: type === "file" ? row.multiple : cleared.multiple,
  };
}

// Ô số để trống = không đặt ràng buộc; giá trị khác đã qua validateRows trước khi gửi.
function numberOrUndefined(raw: string): number | undefined {
  const text = raw.trim();
  return text === "" ? undefined : Number(text);
}

// Kiểm ô số của editor trước khi gửi, lỗi cùng dạng 422 của API ("form_fields[i].attr") để hiện ngay dưới ô. Backend đọc
// max_length vào int: số thập phân / quá lớn làm hỏng cả JSON (400, không chỉ ra ô nào), nên chặn ở đây.
export function validateRows(rows: FieldRow[]): Record<string, string> {
  const errors: Record<string, string> = {};
  rows.forEach((row, i) => {
    if (row.type === "text" || row.type === "textarea") {
      const text = row.maxLength.trim();
      const n = Number(text);
      if (text !== "" && !(Number.isInteger(n) && n >= 1 && n <= MAX_TEXT_LENGTH))
        errors[`form_fields[${i}].max_length`] = `Độ dài tối đa phải là số nguyên từ 1 đến ${MAX_TEXT_LENGTH}`;
    }
    if (row.type === "number")
      for (const [attr, raw] of [
        ["min", row.min],
        ["max", row.max],
      ] as const)
        if (raw.trim() !== "" && !Number.isFinite(Number(raw.trim())))
          errors[`form_fields[${i}].${attr}`] = "Phải là số (dùng dấu chấm cho phần thập phân)";
  });
  return errors;
}

export function rowToField(row: FieldRow): FormField {
  const field: FormField = {
    key: row.key.trim(),
    label: row.label.trim(),
    type: row.type,
    required: row.required,
    active: row.active,
  };
  if (row.help.trim()) field.help = row.help.trim();
  if (row.type === "select")
    field.options = row.optionsText
      .split("\n")
      .map((o) => o.trim())
      .filter(Boolean);
  if (row.type === "text" || row.type === "textarea") field.max_length = numberOrUndefined(row.maxLength);
  if (row.type === "number") {
    field.min = numberOrUndefined(row.min);
    field.max = numberOrUndefined(row.max);
  }
  if (row.type === "file" && row.multiple) field.multiple = true;
  return field;
}

// Lỗi 422 của API có dạng "form_fields[2].options" → { 2: { options: "..." } }; khóa "form_fields" (quá 20 trường) trả riêng.
export function groupFieldErrors(fields: Record<string, string>): {
  rows: Record<number, Record<string, string>>;
  general?: string;
} {
  const rows: Record<number, Record<string, string>> = {};
  for (const [name, message] of Object.entries(fields)) {
    const match = /^form_fields\[(\d+)\]\.(\w+)$/.exec(name);
    if (match) (rows[Number(match[1])] ??= {})[match[2]] = message;
  }
  return { rows, general: fields["form_fields"] };
}
