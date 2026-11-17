// Lùi thời gian khi gọi /refresh gặp lỗi tạm thời (5xx, 429, mạng): Redis/DB chập chờn một giây không được biến thành
// đăng xuất hàng loạt, nhưng cũng không được dồn dập gọi lại.
export const MAX_REFRESH_ATTEMPTS = 3;
const BASE_DELAY_MS = 500;
export const MAX_DELAY_MS = 30_000;

// Retry-After là số giây hoặc ngày HTTP. Trả null khi thiếu / sai định dạng.
function parseRetryAfterMs(header: string | null, now: number): number | null {
  if (!header) return null;
  const value = header.trim();
  if (/^\d+$/.test(value)) return Number(value) * 1000;
  const at = Date.parse(value);
  return Number.isNaN(at) ? null : Math.max(0, at - now);
}

// retryDelayMs: thời gian chờ trước lần thử kế tiếp (attempt tính từ 0 = lần đã thất bại vừa rồi). Tôn trọng Retry-After
// của máy chủ, nếu không thì lùi theo cấp số nhân (500ms, 1s, ...); luôn bị chặn trên ở 30s.
export function retryDelayMs(attempt: number, retryAfterHeader: string | null, now = Date.now()): number {
  const requested = parseRetryAfterMs(retryAfterHeader, now) ?? BASE_DELAY_MS * 2 ** attempt;
  return Math.min(requested, MAX_DELAY_MS);
}

export function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
