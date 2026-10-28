// Chỉ quay lại đường dẫn cùng origin sau khi đăng nhập (chặn open redirect qua ?next=). Phân tích bằng URL như trình
// duyệt — bỏ tab / xuống dòng, đổi "\" thành "/" — rồi so origin, nên "/\t/evil.com", "//evil.com", "/\evil.com",
// "https://evil.com" đều về fallback. fallback bắt buộc truyền: "/" là trang công dân, trang admin phải về ADMIN_HOME.
export function safeNextPath(next: string | null, origin: string, fallback: string): string {
  if (!next) return fallback;
  let url: URL;
  try {
    url = new URL(next, origin);
  } catch {
    return fallback;
  }
  return url.origin === origin ? url.pathname + url.search + url.hash : fallback;
}
