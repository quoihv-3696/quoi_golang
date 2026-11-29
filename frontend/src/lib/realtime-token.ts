// Đọc `exp` (giây Unix) của access JWT để biết token còn dùng được cho kết nối realtime không. Chỉ đọc payload, KHÔNG
// kiểm chữ ký (server mới là nơi xác thực); lỗi định dạng coi như không có hạn.
export function tokenExpiryMs(token: string): number | null {
  const payload = token.split(".")[1];
  if (!payload) return null;
  try {
    const json = atob(payload.replace(/-/g, "+").replace(/_/g, "/"));
    const exp = (JSON.parse(json) as { exp?: unknown }).exp;
    return typeof exp === "number" ? exp * 1000 : null;
  } catch {
    return null;
  }
}

// Token còn hạn quá `marginMs` kể từ bây giờ (mặc định 5 giây: đủ để server nhận trước khi hết hạn).
export function isTokenFresh(token: string | null, marginMs = 5_000, now = Date.now()): token is string {
  if (!token) return false;
  const expiry = tokenExpiryMs(token);
  return expiry !== null && expiry - now > marginMs;
}
