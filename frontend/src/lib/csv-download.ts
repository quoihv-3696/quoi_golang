import type { AccessTokenManager } from "@/lib/access-token-manager";
import { authFetch } from "@/lib/auth-fetch";
import {
  adminTokens,
  ApiError,
  apiErrorCode,
  apiErrorFields,
  apiErrorMessage,
  isAccountLocked,
} from "@/lib/api-client";
import { emitAdminLocked } from "@/lib/admin-session";
import { type ApplicationTab, applicationListFilters, resolveTab } from "@/lib/admin-applications";
import type { StaffRole } from "@/lib/admin-roles";

// Tải tệp CSV từ API quản trị (phase 17). Tệp đi qua fetch (không phải liên kết thẳng) để lỗi JSON của API (4xx) hiện
// thành thông báo thay vì mở một trang JSON; authFetch gắn Bearer và tự refresh khi 401.

export const EXPORT_PATHS = {
  citizens: "/admin/export/citizens.csv",
  staff: "/admin/export/staff.csv",
  departments: "/admin/export/departments.csv",
  serviceTypes: "/admin/export/service-types.csv",
  applications: "/admin/export/applications.csv",
} as const;

export const importTemplatePath = (entity: string) => `/admin/import/${entity}/template`;

// Tên tệp từ Content-Disposition: ưu tiên filename* (RFC 5987, mã hóa %), rồi filename. Không có thì null.
export function filenameFromDisposition(header: string | null): string | null {
  if (!header) return null;
  const extended = /filename\*\s*=\s*([^']*)'[^']*'([^;]+)/i.exec(header);
  if (extended) {
    try {
      return sanitizeFilename(decodeURIComponent(extended[2].trim()));
    } catch {
      // filename* sai mã hóa: thử filename thường.
    }
  }
  const plain = /filename\s*=\s*(?:"((?:[^"\\]|\\.)*)"|([^;]+))/i.exec(header);
  const raw = plain?.[1]?.replace(/\\(.)/g, "$1") ?? plain?.[2]?.trim();
  return raw ? sanitizeFilename(raw) : null;
}

// Bỏ phần thư mục và ký tự điều khiển: tên tệp do server gửi không được dẫn ra ngoài thư mục tải xuống.
function sanitizeFilename(name: string): string | null {
  const base = name.split(/[\\/]/).pop() ?? "";
  const cleaned = base.replace(/[\u0000-\u001f]/g, "").trim();
  return cleaned || null;
}

// Lỗi của một lần tải tệp thất bại: thông báo tiếng Việt từ JSON lỗi của API, không có thì theo mã HTTP. Dùng chung cho
// tải CSV và xem trước tài liệu hồ sơ.
export async function failureFrom(response: Response): Promise<ApiError> {
  let body: unknown;
  try {
    body = await response.json();
  } catch {
    body = undefined;
  }
  const fallback =
    response.status === 401
      ? "Phiên đăng nhập đã hết hạn."
      : response.status === 403
        ? "Bạn không có quyền tải tệp này."
        : "Chưa tải được tệp, vui lòng thử lại.";
  return new ApiError(apiErrorMessage(body, fallback), apiErrorFields(body), response.status, apiErrorCode(body));
}

// downloadCsv tải `path + query` của API quản trị; xem downloadViaAuthFetch.
export function downloadCsv(path: string, query = "", fallbackName = "export.csv"): Promise<string> {
  return downloadViaAuthFetch(adminTokens, `/api${path}${query}`, fallbackName);
}

// downloadViaAuthFetch tải `url` (đường dẫn API đầy đủ) bằng Bearer của manager rồi lưu bằng <a download>; trả tên tệp đã
// lưu (Content-Disposition, không có thì fallbackName). Một liên kết <a href> thẳng tới API không mang được Bearer nên 401.
// Lỗi mạng / lỗi API ném ApiError (status 401 = hết phiên: người gọi làm mới phiên để shell đưa về trang đăng nhập).
export async function downloadViaAuthFetch(
  manager: AccessTokenManager,
  url: string,
  fallbackName: string,
): Promise<string> {
  let response: Response;
  try {
    response = await authFetch(manager, url);
  } catch {
    throw new ApiError("Không kết nối được máy chủ. Vui lòng thử lại.");
  }
  if (!response.ok) {
    if (manager === adminTokens && (await isAccountLocked(response))) emitAdminLocked();
    throw await failureFrom(response);
  }
  let blob: Blob;
  try {
    blob = await response.blob();
  } catch {
    throw new ApiError("Tải tệp bị gián đoạn, vui lòng thử lại.");
  }
  const filename = filenameFromDisposition(response.headers.get("Content-Disposition")) ?? fallbackName;
  saveBlob(blob, filename);
  return filename;
}

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.style.display = "none";
  document.body.appendChild(link);
  link.click();
  link.remove();
  // Để trình duyệt kịp bắt đầu tải rồi mới thu hồi URL.
  setTimeout(() => URL.revokeObjectURL(url), 0);
}

// Query export hồ sơ từ tab + bộ lọc trên URL, làm sạch đúng như danh sách (không có page / size).
export function applicationsExportQuery(params: Record<string, string>, role: StaffRole): string {
  const tab: ApplicationTab = resolveTab(params.tab ?? "", role);
  const search = new URLSearchParams({ tab });
  for (const [key, value] of Object.entries(applicationListFilters(params))) {
    if (value !== undefined) search.set(key, String(value));
  }
  return `?${search.toString()}`;
}
