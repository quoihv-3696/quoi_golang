import { apiErrorFields, apiErrorMessage } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import { citizenApi, emitCitizenSession } from "@/lib/citizen-session";

// Đăng nhập / đăng ký / đăng xuất / thông tin công dân qua API phase 04. Lỗi API được đổi thành thông báo tiếng Việt
// (và lỗi theo từng ô với 422 / 409) để form hiển thị.

const NETWORK_ERROR = "Không kết nối được máy chủ. Vui lòng thử lại.";

// citizen_id_number: hộp thoại đăng nhập lại điền sẵn và khóa ô CCCD bằng giá trị này.
export type CurrentCitizen = {
  id: number;
  full_name: string;
  citizen_id_number: string;
  must_change_password: boolean;
};

export type AuthResult =
  { ok: true; fullName: string } | { ok: false; message: string; fields: Record<string, string>; registered?: boolean };

type LoginBody = components["schemas"]["dto.LoginCitizenRequest"];
type RegisterBody = components["schemas"]["dto.RegisterCitizenRequest"];

// fetchCurrentCitizen trả null khi chưa đăng nhập hoặc phiên đã hết (401); lỗi khác (mạng, 5xx) được ném lên.
export async function fetchCurrentCitizen(): Promise<CurrentCitizen | null> {
  let result;
  try {
    result = await citizenApi.GET("/me");
  } catch {
    throw new Error(NETWORK_ERROR);
  }
  const { data, error, response } = result;
  if (response.status === 401) return null;
  if (!data?.id) throw new Error(apiErrorMessage(error, "Không tải được thông tin tài khoản."));
  return {
    id: data.id,
    full_name: data.full_name ?? "",
    citizen_id_number: data.citizen_id_number ?? "",
    must_change_password: data.must_change_password ?? false,
  };
}

// loginCitizen: API đặt cookie phiên khi đăng nhập được (token trong body chỉ dành cho Swagger, không lưu); 401 sai thông tin, 403 bị khóa, 429 sai quá nhiều lần đều trả thông báo
// tiếng Việt của API.
export async function loginCitizen(body: LoginBody): Promise<AuthResult> {
  let result;
  try {
    result = await citizenApi.POST("/auth/login", { body });
  } catch {
    return { ok: false, message: NETWORK_ERROR, fields: {} };
  }
  const { data, error } = result;
  if (!data?.token) {
    return {
      ok: false,
      message: apiErrorMessage(error, "Đăng nhập không thành công, vui lòng thử lại."),
      fields: apiErrorFields(error),
    };
  }
  emitCitizenSession("signed-in");
  return { ok: true, fullName: data.citizen?.full_name ?? "" };
}

// registerCitizen tạo tài khoản rồi tự đăng nhập bằng chính CCCD + mật khẩu vừa nhập (API đăng ký không trả token).
// registered = true khi tài khoản đã tạo nhưng chưa đăng nhập được: form không được báo "đăng ký thất bại".
export async function registerCitizen(body: RegisterBody): Promise<AuthResult> {
  let result;
  try {
    result = await citizenApi.POST("/auth/register", { body });
  } catch {
    return { ok: false, message: NETWORK_ERROR, fields: {} };
  }
  const { data, error } = result;
  if (!data) {
    return {
      ok: false,
      message: apiErrorMessage(error, "Đăng ký không thành công, vui lòng thử lại."),
      fields: apiErrorFields(error),
    };
  }
  const login = await loginCitizen({ citizen_id_number: body.citizen_id_number, password: body.password });
  return login.ok ? login : { ...login, registered: true };
}

// Đang đăng xuất do người dùng bấm (khác 401 do phiên hết hạn): các trang cần đăng nhập đọc cờ này trong lúc nghe
// "signed-out" để chuyển về /login thay vì mở hộp thoại đăng nhập lại. Người nghe được gọi đồng bộ nên cờ chỉ bật trong
// lúc phát sự kiện.
let deliberateSignOut = false;
export const isDeliberateSignOut = () => deliberateSignOut;

// logoutCitizen thu hồi phiên trên máy chủ (API xóa cookie, kể cả khi token đã chết và trả 401) rồi luôn đưa giao diện
// về khách. Trả false khi máy chủ chưa thu hồi được (mạng / 503): cookie còn đó, phiên cũ còn hiệu lực tới khi hết hạn.
export async function logoutCitizen(): Promise<boolean> {
  try {
    const { response } = await citizenApi.POST("/auth/logout");
    // 401: phiên đã hết hiệu lực từ trước, coi như đã đăng xuất.
    const revoked = response.ok || response.status === 401;
    if (revoked) {
      deliberateSignOut = true;
      try {
        emitCitizenSession("signed-out");
      } finally {
        deliberateSignOut = false;
      }
    }
    return revoked;
  } catch {
    return false;
  }
}
