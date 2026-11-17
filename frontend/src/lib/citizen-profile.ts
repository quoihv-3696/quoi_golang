import { apiErrorFields, apiErrorMessage, apiRequest } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import { citizenApi, citizenTokens } from "@/lib/citizen-session";

// Hồ sơ cá nhân và đổi mật khẩu của công dân qua API phase 11 / phase 05. Lỗi API (422 / 409 / 429) được đổi thành
// ApiError mang thông báo tiếng Việt, lỗi theo từng ô và mã HTTP; 409 stale_update nhận ra qua isStaleUpdate.

export type CitizenProfile = components["schemas"]["dto.ProfileResponse"];
export type RecentApplication = components["schemas"]["dto.RecentApplicationResponse"];
// PUT thay toàn bộ phần hồ sơ tự sửa được (không gửi CCCD); updated_at là phiên bản đã đọc cho khóa lạc quan.
export type CitizenProfileInput = Required<
  Pick<
    components["schemas"]["dto.UpdateProfileRequest"],
    "full_name" | "date_of_birth" | "gender" | "permanent_address" | "phone" | "email" | "updated_at"
  >
> & { address: string | null };

const NETWORK_ERROR = "Không kết nối được máy chủ. Vui lòng thử lại.";

// Hồ sơ lưu theo id công dân để người khác đăng nhập cùng tab không thấy dữ liệu cũ; đăng xuất thì xóa cả nhóm.
export const CITIZEN_PROFILE_QUERY_PREFIX = ["citizen", "profile"] as const;
export const citizenProfileKey = (citizenId: number) => [...CITIZEN_PROFILE_QUERY_PREFIX, citizenId] as const;

export function fetchCitizenProfile(): Promise<CitizenProfile> {
  return apiRequest(() => citizenApi.GET("/me/profile"), "Không tải được hồ sơ cá nhân.");
}

export function updateCitizenProfile(body: CitizenProfileInput): Promise<CitizenProfile> {
  return apiRequest(() => citizenApi.PUT("/me/profile", { body }), "Chưa lưu được hồ sơ cá nhân.");
}

export type ChangePasswordResult = { ok: true } | { ok: false; message: string; fields: Record<string, string> };

// Đổi mật khẩu: API mở phiên mới (access token trong body, cookie refresh mới); mọi phiên cũ bị thu hồi.
// 422 sai mật khẩu hiện tại / mật khẩu mới không hợp lệ (fields), 429 sai quá nhiều lần: API đã có thông báo tiếng Việt.
export async function changeCitizenPassword(body: {
  current_password: string;
  new_password: string;
}): Promise<ChangePasswordResult> {
  let result;
  try {
    result = await citizenApi.PUT("/me/password", { body });
  } catch {
    return { ok: false, message: NETWORK_ERROR, fields: {} };
  }
  const accessToken = result.data?.access_token;
  if (result.response.ok && accessToken) {
    citizenTokens.setSession(accessToken);
    return { ok: true };
  }
  return {
    ok: false,
    message: apiErrorMessage(result.error, "Chưa đổi được mật khẩu, vui lòng thử lại."),
    fields: apiErrorFields(result.error),
  };
}
