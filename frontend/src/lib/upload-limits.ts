import { useQuery } from "@tanstack/react-query";

import { api, apiErrorMessage, apiRequest } from "@/lib/api-client";

// Giới hạn tệp đính kèm lấy từ GET /api/upload-limits (công khai): dung lượng một tệp (MAX_UPLOAD_MB), số tệp mỗi lần
// nộp và các MIME được nhận. Backend vẫn kiểm lại theo nội dung tệp; ở đây chỉ để chặn sớm và hiển thị đúng con số.

export type UploadLimits = { maxFileBytes: number; maxFiles: number; allowedTypes: readonly string[] };

const MB = 1024 * 1024;

// Giá trị dùng khi API chưa trả về (đang tải hoặc lỗi): trùng mặc định cũ của backend.
export const DEFAULT_UPLOAD_LIMITS: UploadLimits = {
  maxFileBytes: 10 * MB,
  maxFiles: 10,
  allowedTypes: ["application/pdf", "image/jpeg", "image/png"],
};

export const UPLOAD_LIMITS_QUERY_KEY = ["upload-limits"] as const;

// Đuôi tệp và nhãn hiển thị của các MIME đã biết. MIME lạ không có đuôi (vẫn nằm trong accept), nhãn lấy từ phần sau dấu "/".
const KNOWN_TYPES: Record<string, { label: string; extensions: readonly string[] }> = {
  "application/pdf": { label: "PDF", extensions: [".pdf"] },
  "image/jpeg": { label: "JPG", extensions: [".jpg", ".jpeg"] },
  "image/png": { label: "PNG", extensions: [".png"] },
};

export const extensionsOf = (types: readonly string[]): string[] =>
  types.flatMap((type) => [...(KNOWN_TYPES[type]?.extensions ?? [])]);

// Giá trị cho thuộc tính accept của ô chọn tệp: MIME và đuôi tệp.
export const acceptAttribute = (types: readonly string[]): string => [...types, ...extensionsOf(types)].join(",");

// "PDF, JPG hoặc PNG".
export function typeListLabel(types: readonly string[]): string {
  const labels = [
    ...new Set(types.map((type) => KNOWN_TYPES[type]?.label ?? (type.split("/").pop() ?? type).toUpperCase())),
  ];
  if (labels.length <= 1) return labels.join("");
  return `${labels.slice(0, -1).join(", ")} hoặc ${labels[labels.length - 1]}`;
}

// formatLimitMB: 10485760 -> "10", 2621440 -> "2.5".
export const formatLimitMB = (bytes: number): string => String(Number((bytes / MB).toFixed(1)));

// Một tệp có nằm trong các kiểu được nhận không. Một số trình duyệt / hệ điều hành báo file.type rỗng cho tệp hợp lệ:
// khi đó xét theo đuôi tệp.
export function isAllowedFile(file: File, types: readonly string[]): boolean {
  if (file.type) return types.includes(file.type);
  const name = file.name.toLowerCase();
  return extensionsOf(types).some((ext) => name.endsWith(ext));
}

type UploadLimitsBody = { max_file_bytes?: number; max_files?: number; allowed_types?: string[] };

// Giá trị thiếu hoặc không hợp lệ thì rơi về mặc định, để một phản hồi hỏng không chặn mọi lần chọn tệp.
export function normalizeUploadLimits(body: UploadLimitsBody | undefined): UploadLimits {
  const bytes = body?.max_file_bytes;
  const files = body?.max_files;
  const types = body?.allowed_types?.filter((type) => typeof type === "string" && type !== "");
  return {
    maxFileBytes: typeof bytes === "number" && bytes > 0 ? bytes : DEFAULT_UPLOAD_LIMITS.maxFileBytes,
    maxFiles:
      typeof files === "number" && Number.isInteger(files) && files > 0 ? files : DEFAULT_UPLOAD_LIMITS.maxFiles,
    allowedTypes: types && types.length > 0 ? types : DEFAULT_UPLOAD_LIMITS.allowedTypes,
  };
}

export async function fetchUploadLimits(): Promise<UploadLimits> {
  return normalizeUploadLimits(await apiRequest(() => api.GET("/upload-limits"), "Không tải được giới hạn tệp."));
}

// useUploadLimits: tải một lần cho cả phiên trang (giới hạn chỉ đổi khi triển khai lại backend). Trong lúc tải hoặc khi
// lỗi dùng mặc định cũ.
export function useUploadLimits(): UploadLimits {
  const { data } = useQuery({
    queryKey: UPLOAD_LIMITS_QUERY_KEY,
    queryFn: fetchUploadLimits,
    staleTime: Infinity,
    retry: 1,
    refetchOnWindowFocus: false,
  });
  return data ?? DEFAULT_UPLOAD_LIMITS;
}

// Thông báo 429: "Bạn gửi quá nhiều lần, thử lại sau N giây" với N từ header Retry-After; thiếu header thì dùng
// thông báo của API.
export function tooManyRequestsMessage(response: Response, error: unknown): string {
  const seconds = Number(response.headers.get("Retry-After"));
  if (Number.isFinite(seconds) && seconds > 0) {
    return `Bạn gửi quá nhiều lần, thử lại sau ${Math.ceil(seconds)} giây.`;
  }
  return apiErrorMessage(error, "Bạn gửi quá nhiều lần, vui lòng thử lại sau.");
}
