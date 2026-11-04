// Đường dẫn trang công dân dùng ở nhiều nơi (trang quản trị dùng admin-paths).
export const CITIZEN_LOGIN = "/login";
export const CITIZEN_REGISTER = "/register";
// Trang đăng nhập / đăng ký: không giữ ?next= trỏ về chính chúng.
export const CITIZEN_AUTH_PAGES: readonly string[] = [CITIZEN_LOGIN, CITIZEN_REGISTER];
// Hồ sơ cá nhân và đổi mật khẩu của công dân đã đăng nhập.
export const CITIZEN_PROFILE = "/profile";
export const CITIZEN_PASSWORD = "/profile/password";
// Trang chi tiết dịch vụ công khai và trang nộp hồ sơ của nó (id dạng chuỗi khi lấy nguyên từ URL).
export const publicServicePath = (serviceId: number | string) => `/services/${serviceId}`;
export const serviceApplyPath = (serviceId: number | string) => `${publicServicePath(serviceId)}/apply`;
// Thông báo của công dân đã đăng nhập.
export const CITIZEN_NOTIFICATIONS = "/notifications";
// Hồ sơ của tôi: danh sách và chi tiết một hồ sơ (theo mã hồ sơ).
export const CITIZEN_APPLICATIONS = "/applications";
export const applicationPath = (code: string) => `${CITIZEN_APPLICATIONS}/${encodeURIComponent(code)}`;
