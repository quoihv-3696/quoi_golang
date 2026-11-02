// Đường dẫn trang công dân dùng ở nhiều nơi (trang quản trị dùng admin-paths).
export const CITIZEN_LOGIN = "/login";
export const CITIZEN_REGISTER = "/register";
// Trang đăng nhập / đăng ký: không giữ ?next= trỏ về chính chúng.
export const CITIZEN_AUTH_PAGES: readonly string[] = [CITIZEN_LOGIN, CITIZEN_REGISTER];
