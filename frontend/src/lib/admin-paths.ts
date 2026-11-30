// Đường dẫn trang quản trị: toàn bộ admin UI nằm dưới /admin, "/" để dành cho trang công dân. Menu, liên kết và chuyển
// trang đều lấy đường dẫn ở đây, không tự ghép chuỗi tại chỗ.
export const ADMIN_HOME = "/admin";
export const ADMIN_LOGIN = "/admin/login";
export const ADMIN_CHANGE_PASSWORD = "/admin/change-password";

// Hồ sơ phía cán bộ: danh sách và chi tiết một hồ sơ (theo id).
export const ADMIN_APPLICATIONS = `${ADMIN_HOME}/applications`;
export const adminApplicationPath = (id: number) => `${ADMIN_APPLICATIONS}/${id}`;

export const ADMIN_DEPARTMENTS = `${ADMIN_HOME}/departments`;
export const adminDepartmentPath = (id: number) => `${ADMIN_DEPARTMENTS}/${id}`;

// Trang con của dịch vụ / người dùng dựng tiếp ở service-type-paths.ts / user-paths.ts.
export const ADMIN_SERVICE_TYPES = `${ADMIN_HOME}/service-types`;
export const ADMIN_USERS = `${ADMIN_HOME}/users`;

export const ADMIN_ACTIVITY_LOGS = `${ADMIN_HOME}/activity-logs`;
export const ADMIN_IMPORT_EXPORT = `${ADMIN_HOME}/import-export`;

// Tin nhắn nội bộ: mở thẳng một cuộc trò chuyện bằng ?thread=<id>.
export const ADMIN_MESSAGES = `${ADMIN_HOME}/messages`;
export const adminMessagesPath = (threadId?: number) =>
  threadId ? `${ADMIN_MESSAGES}?thread=${threadId}` : ADMIN_MESSAGES;
