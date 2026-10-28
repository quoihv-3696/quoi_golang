// Chỉ quay lại đường dẫn cùng origin sau khi đăng nhập (chặn open redirect qua ?next=). Phân tích bằng URL như trình
// duyệt — bỏ tab / xuống dòng, đổi "\" thành "/" — rồi so origin, nên "/\t/evil.com", "//evil.com", "/\evil.com",
// "https://evil.com" đều về trang chủ.
export function safeNextPath(next: string | null, origin: string): string {
  if (!next) return "/";
  let url: URL;
  try {
    url = new URL(next, origin);
  } catch {
    return "/";
  }
  return url.origin === origin ? url.pathname + url.search + url.hash : "/";
}
