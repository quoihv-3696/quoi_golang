// Trạng thái tài khoản (công dân và cán bộ), khớp models.AccountStatus ở backend.
export type AccountStatus = "active" | "locked";

export const ACCOUNT_STATUS_LABELS: Record<AccountStatus, string> = {
  active: "Đang hoạt động",
  locked: "Đã khóa",
};

// Tham số ?status= lạ trên URL thì bỏ qua (không lọc) thay vì gửi API và nhận 422.
export function parseAccountStatus(raw: string | undefined): AccountStatus | undefined {
  return raw === "active" || raw === "locked" ? raw : undefined;
}
