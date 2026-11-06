import { apiErrorCode, apiErrorFields, apiErrorMessage, apiRequest, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import { APPLICATION_STATUS_LABELS, APPLICATION_STATUSES } from "@/lib/application-status";
import { citizenApi } from "@/lib/citizen-session";
import { goTrimSpace } from "@/lib/text-length";
import { tooManyRequestsMessage } from "@/lib/upload-limits";

// Hồ sơ của công dân qua API phase 14: danh sách, chi tiết kèm tiến trình, tải tài liệu, nộp bổ sung.

export type MyApplicationRow = components["schemas"]["dto.RecentApplicationResponse"];
export type ApplicationDetail = components["schemas"]["dto.MyApplicationDetailResponse"];
export type ApplicationDocument = components["schemas"]["dto.ApplicationDocumentResponse"];
export type ApplicationEvent = components["schemas"]["dto.ApplicationEventResponse"];
export type ApplicationFormField = components["schemas"]["dto.PublicFormField"];
export type ApplicationListStatus = NonNullable<MyApplicationRow["status"]>;
export type MyApplicationList = { data: MyApplicationRow[]; meta: ListMeta };

// Bộ lọc trạng thái trên URL (?status=); thứ tự theo vòng đời hồ sơ, nhãn dùng chung với huy hiệu trạng thái.
export const STATUS_FILTER_OPTIONS: readonly { value: ApplicationListStatus; label: string }[] =
  APPLICATION_STATUSES.map((value) => ({ value, label: APPLICATION_STATUS_LABELS[value] }));

// Khóa theo id công dân; đăng xuất thì xóa cả nhóm (use-current-citizen).
export const CITIZEN_APPLICATIONS_QUERY_PREFIX = ["citizen", "applications"] as const;
export const applicationsScopeKey = (citizenId: number) => [...CITIZEN_APPLICATIONS_QUERY_PREFIX, citizenId] as const;
// Mọi trang / bộ lọc của danh sách (làm mới cả nhóm khi trạng thái một hồ sơ đổi).
export const applicationListsKey = (citizenId: number) => [...applicationsScopeKey(citizenId), "list"] as const;
export const applicationListKey = (citizenId: number, status: string, page: number, size: number) =>
  [...applicationListsKey(citizenId), { status, page, size }] as const;
export const applicationDetailKey = (citizenId: number, code: string) =>
  [...applicationsScopeKey(citizenId), "detail", code] as const;

// Chỉ gửi status hợp lệ: giá trị lạ trên URL được coi như "tất cả" (API trả 422 với status lạ).
export const parseStatusFilter = (raw: string): ApplicationListStatus | undefined =>
  STATUS_FILTER_OPTIONS.find((o) => o.value === raw)?.value;

export async function fetchMyApplications(params: {
  page: number;
  size: number;
  status?: ApplicationListStatus;
}): Promise<MyApplicationList> {
  const { page, size, status } = params;
  const query = { page, size, ...(status ? { status } : {}) };
  const body = await apiRequest(
    () => citizenApi.GET("/me/applications", { params: { query } }),
    "Không tải được danh sách hồ sơ.",
  );
  const data = body?.data ?? [];
  return {
    data,
    meta: { page: body?.meta?.page ?? page, size: body?.meta?.size ?? size, total: body?.meta?.total ?? data.length },
  };
}

export async function fetchMyApplication(code: string): Promise<ApplicationDetail> {
  return apiRequest(
    () => citizenApi.GET("/me/applications/{code}", { params: { path: { code } } }),
    "Không tải được hồ sơ.",
  );
}

// Liên kết tải tệp (cookie cùng origin đi kèm); server trả attachment nên trình duyệt tự tải xuống.
export const documentDownloadUrl = (code: string, docId: number) =>
  `/api/me/applications/${encodeURIComponent(code)}/documents/${docId}`;

// conflict: 409, hồ sơ không còn ở trạng thái yêu cầu bổ sung; validation: 422 (fields: files / note); password: 403
// phải đổi mật khẩu; gone: 404; unavailable: lỗi mạng hoặc 5xx (chưa rõ máy chủ đã nhận bổ sung hay chưa); other: 413,
// 429, ...
export type SupplementFailureKind = "conflict" | "validation" | "password" | "gone" | "unavailable" | "other";
export type SupplementOutcome =
  | { ok: true; data: ApplicationDetail }
  | { ok: false; kind: SupplementFailureKind; message: string; fields: { files?: string; note?: string } };

const NETWORK_ERROR = "Không kết nối được máy chủ. Vui lòng thử lại.";
const TOO_LARGE = "Tệp tải lên vượt quá dung lượng cho phép, vui lòng chọn tệp nhỏ hơn.";

// Nộp bổ sung (multipart): note tùy chọn + các phần file_1..file_N. Lỗi theo từng phần file_N được gộp vào ô "files".
export async function submitSupplement(code: string, files: File[], note: string): Promise<SupplementOutcome> {
  const body = new FormData();
  const trimmed = goTrimSpace(note); // trim như server (Go TrimSpace), khớp bộ đếm của form
  if (trimmed) body.append("note", trimmed);
  files.forEach((file, i) => body.append(`file_${i + 1}`, file));
  let result;
  try {
    // bodySerializer trả nguyên FormData: trình duyệt tự đặt Content-Type kèm boundary.
    result = await citizenApi.POST("/me/applications/{code}/supplements", {
      params: { path: { code } },
      body: { file_1: "" },
      bodySerializer: () => body,
    });
  } catch {
    return { ok: false, kind: "unavailable", message: NETWORK_ERROR, fields: {} };
  }
  const { response, data, error } = result;
  if (response.ok && data) return { ok: true, data };

  const message =
    response.status === 429
      ? tooManyRequestsMessage(response, error)
      : apiErrorMessage(error, response.status === 413 ? TOO_LARGE : "Chưa nộp được bổ sung, vui lòng thử lại.");
  const raw = apiErrorFields(error);
  const fileErrors = Object.entries(raw).filter(([name]) => name === "files" || /^file_\d+$/.test(name));
  const fields = { files: fileErrors[0]?.[1], note: raw.note };
  const fail = (kind: SupplementFailureKind) => ({ ok: false as const, kind, message, fields });
  if (response.status === 422) return fail("validation");
  if (response.status === 409) return fail("conflict");
  if (response.status === 404) return fail("gone");
  if (response.status === 403 && apiErrorCode(error) === "password_change_required") return fail("password");
  if (response.status >= 500) return fail("unavailable");
  return fail("other");
}
