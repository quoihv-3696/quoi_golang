import { apiErrorCode, apiErrorFields, apiErrorMessage } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import type { ApplyValues } from "@/lib/application-schema";
import { citizenApi } from "@/lib/citizen-session";
import type { ServiceFormField } from "@/lib/service-catalog";
import { tooManyRequestsMessage } from "@/lib/upload-limits";

// Nộp hồ sơ dịch vụ (POST /api/applications, multipart/form-data): form_data là JSON giá trị các trường (đúng kiểu), tệp
// gửi thành các phần file_1..file_N, trường kiểu file ghi tên phần của mình ("file_1" hoặc ["file_2","file_3"]).

export type SubmittedApplication = components["schemas"]["dto.SubmitApplicationResponse"];

// validation: 422 (fields = lỗi theo key trường); stale: 409 stale_update, biểu mẫu dịch vụ đã đổi; gone: 404, dịch vụ
// không còn nhận hồ sơ; password: 403 phải đổi mật khẩu trước; other: 413, 409 conflict, lỗi mạng, ...
export type SubmitFailureKind = "validation" | "stale" | "gone" | "password" | "other";
export type SubmitOutcome =
  | { ok: true; data: SubmittedApplication }
  | { ok: false; kind: SubmitFailureKind; message: string; fields: Record<string, string> };

const NETWORK_ERROR = "Không kết nối được máy chủ. Vui lòng thử lại.";
const FALLBACK_ERROR = "Chưa nộp được hồ sơ, vui lòng thử lại.";
const TOO_LARGE = "Tệp tải lên vượt quá dung lượng cho phép, vui lòng chọn tệp nhỏ hơn.";

// buildSubmission dựng body multipart. owners ánh xạ tên phần tệp (file_N) về key trường đã dùng phần đó, để đưa lỗi
// của server về đúng ô. Ô trống (chuỗi rỗng, chưa chọn tệp) không đưa vào form_data.
export function buildSubmission(
  serviceId: number,
  serviceVersion: string,
  fields: readonly ServiceFormField[],
  values: ApplyValues,
) {
  const body = new FormData();
  const owners: Record<string, string> = {};
  const formData: Record<string, unknown> = {};
  let part = 0;
  for (const f of fields) {
    const value = values[f.key];
    if (f.type === "file") {
      const files = Array.isArray(value) ? value : [];
      if (files.length === 0) continue;
      const names = files.map((file) => {
        const name = `file_${++part}`;
        body.append(name, file);
        owners[name] = f.key;
        return name;
      });
      formData[f.key] = f.multiple ? names : names[0];
    } else if (f.type === "checkbox") {
      formData[f.key] = value === true;
    } else if (typeof value === "string" && value.trim() !== "") {
      formData[f.key] = f.type === "number" ? Number(value) : value.trim();
    }
  }
  body.append("service_type_id", String(serviceId));
  if (serviceVersion) body.append("service_version", serviceVersion);
  body.append("form_data", JSON.stringify(formData));
  return { body, owners };
}

// Đổi lỗi theo ô của server về key trường: file_N → trường dùng phần đó; form_data / service_type_id (không thuộc ô nào)
// được gộp vào thông báo chung.
function mapFields(raw: Record<string, string>, owners: Record<string, string>, keys: ReadonlySet<string>) {
  const fields: Record<string, string> = {};
  const general: string[] = [];
  for (const [name, message] of Object.entries(raw)) {
    const key = owners[name] ?? name;
    if (keys.has(key)) fields[key] ??= message;
    else general.push(message);
  }
  return { fields, general: general.join(" ") };
}

// newIdempotencyKey sinh UUID v4 cho header Idempotency-Key. crypto.randomUUID chỉ có ở ngữ cảnh an toàn (https /
// localhost); chỗ khác dựng từ getRandomValues.
export function newIdempotencyKey(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

// idempotencyKey: cùng một khóa gửi lại (kể cả khi lần trước không nhận được phản hồi) trả hồ sơ đã tạo; 201 của lần
// gửi lại (header Idempotent-Replayed) cũng là thành công.
export async function submitApplication(
  serviceId: number,
  serviceVersion: string,
  fields: readonly ServiceFormField[],
  values: ApplyValues,
  idempotencyKey: string,
): Promise<SubmitOutcome> {
  const { body, owners } = buildSubmission(serviceId, serviceVersion, fields, values);
  let result;
  try {
    // bodySerializer trả nguyên FormData: trình duyệt tự đặt Content-Type kèm boundary.
    result = await citizenApi.POST("/applications", {
      params: { header: { "Idempotency-Key": idempotencyKey } },
      body: { service_type_id: serviceId, form_data: "" },
      bodySerializer: () => body,
    });
  } catch {
    return { ok: false, kind: "other", message: NETWORK_ERROR, fields: {} };
  }
  const { response, data, error } = result;
  if (response.ok && data) return { ok: true, data };

  const code = apiErrorCode(error);
  const message = apiErrorMessage(error, response.status === 413 ? TOO_LARGE : FALLBACK_ERROR);
  const mapped = mapFields(apiErrorFields(error), owners, new Set(fields.map((f) => f.key)));
  const fail = (kind: SubmitFailureKind, text = message) => ({
    ok: false as const,
    kind,
    message: text,
    fields: mapped.fields,
  });
  if (response.status === 429) return fail("other", tooManyRequestsMessage(response, error));
  if (response.status === 422) return fail("validation", mapped.general || message);
  if (response.status === 409 && code === "stale_update") return fail("stale");
  if (response.status === 404) return fail("gone");
  if (response.status === 403 && code === "password_change_required") return fail("password");
  return fail("other");
}
