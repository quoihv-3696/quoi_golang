// Header chống CSRF cho các endpoint dựa vào cookie (refresh, logout): form cross-site không gửi được header tùy biến này.
export const PSMS_CLIENT_HEADER = { "X-Requested-With": "psms" } as const;

// Tham số cho openapi-fetch: logout khai báo header này là bắt buộc trong Swagger.
export const LOGOUT_INIT = { params: { header: PSMS_CLIENT_HEADER } } as const;
