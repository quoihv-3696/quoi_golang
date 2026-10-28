import { apiErrorFields, apiErrorMessage } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import { citizenApi, clearCitizenToken, setCitizenToken } from "@/lib/citizen-session";

// Đăng nhập / đăng ký / đăng xuất / thông tin công dân qua API phase 04. Lỗi API được đổi thành thông báo tiếng Việt
// (và lỗi theo từng ô với 422 / 409) để form hiển thị.

const NETWORK_ERROR = "Không kết nối được máy chủ. Vui lòng thử lại.";

export type CurrentCitizen = { id: number; full_name: string; must_change_password: boolean };

export type AuthResult =
  { ok: true; fullName: string } | { ok: false; message: string; fields: Record<string, string>; registered?: boolean };

type LoginBody = components["schemas"]["dto.LoginCitizenRequest"];
type RegisterBody = components["schemas"]["dto.RegisterCitizenRequest"];

export async function fetchCurrentCitizen(): Promise<CurrentCitizen> {
  let result;
  try {
    result = await citizenApi.GET("/me");
  } catch {
    throw new Error(NETWORK_ERROR);
  }
  const { data, error } = result;
  if (!data?.id) throw new Error(apiErrorMessage(error, "Không tải được thông tin tài khoản."));
  return { id: data.id, full_name: data.full_name ?? "", must_change_password: data.must_change_password ?? false };
}

// loginCitizen lưu token khi đăng nhập được; 401 sai thông tin, 403 bị khóa, 429 sai quá nhiều lần đều trả thông báo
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
  setCitizenToken(data.token);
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

// logoutCitizen thu hồi token trên máy chủ rồi luôn xóa token ở trình duyệt. Trả false khi máy chủ chưa thu hồi được
// (mạng / 503): máy này đã đăng xuất nhưng token cũ còn hiệu lực tới khi hết hạn.
export async function logoutCitizen(): Promise<boolean> {
  try {
    const { response } = await citizenApi.POST("/auth/logout");
    // 401: token đã hết hiệu lực từ trước, coi như đã đăng xuất.
    return response.ok || response.status === 401;
  } catch {
    return false;
  } finally {
    clearCitizenToken();
  }
}
