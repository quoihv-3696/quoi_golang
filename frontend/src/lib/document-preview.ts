import { ApiError } from "@/lib/api-client";
import { failureFrom } from "@/lib/csv-download";

// Loại tệp xem trước được trong popup — đúng danh sách backend nhận (storage.allowedTypes, kiểm theo nội dung tệp).
const PREVIEW_TYPES = ["application/pdf", "image/jpeg", "image/png"] as const;
export type PreviewType = (typeof PREVIEW_TYPES)[number];

export function previewTypeOf(mimeType: string | null | undefined): PreviewType | null {
  return PREVIEW_TYPES.find((t) => t === mimeType) ?? null;
}

// Tải tài liệu bằng fetch (cookie đăng nhập đi kèm vì cùng origin) để hiển thị trong popup: Content-Disposition:
// attachment của API chỉ có tác dụng khi trình duyệt điều hướng tới URL, không ảnh hưởng fetch. Blob được gắn lại đúng
// kiểu đã kiểm (không tin Content-Type của response) nên trình duyệt chỉ hiển thị nó như PDF / ảnh, không bao giờ như HTML.
export async function fetchDocumentBlob(url: string, type: PreviewType, signal: AbortSignal): Promise<Blob> {
  let response: Response;
  try {
    response = await fetch(url, { credentials: "include", signal });
  } catch (err) {
    if (signal.aborted) throw err;
    throw new ApiError("Không kết nối được máy chủ. Vui lòng thử lại.");
  }
  if (!response.ok) throw await failureFrom(response);
  try {
    return new Blob([await response.blob()], { type });
  } catch (err) {
    if (signal.aborted) throw err;
    throw new ApiError("Tải tệp bị gián đoạn, vui lòng thử lại.");
  }
}
