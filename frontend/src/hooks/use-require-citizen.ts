"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { markSessionExpired } from "@/hooks/use-session-expired";
import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { type CurrentCitizen, isDeliberateSignOut } from "@/lib/citizen-auth";
import { CITIZEN_LOGIN, CITIZEN_PASSWORD } from "@/lib/citizen-paths";
import { subscribeCitizenSession } from "@/lib/citizen-session";

type RequireCitizenOptions = {
  // Trang gọi API chỉ dành cho tài khoản đã đổi mật khẩu (API trả 403 password_change_required): tài khoản còn cờ
  // must_change_password được chuyển sang trang đổi mật khẩu.
  requirePasswordChanged?: boolean;
  // Trang có form đang nhập dở (nộp hồ sơ, bổ sung): khi phiên hết hạn giữa chừng vẫn trả công dân đã biết lần cuối để nội
  // dung không bị gỡ khỏi cây component (mất chữ và tệp đã chọn). Mặc định trang trả citizen undefined (hiện khung chờ)
  // dưới hộp thoại đăng nhập lại và dựng lại nội dung khi đăng nhập xong.
  keepOnSessionExpired?: boolean;
};

// Vì sao phiên kết thúc mà trang không được mở hộp thoại đăng nhập lại.
type EndedBy = "locked" | "signed-out";

// useRequireCitizen cho trang cần đăng nhập. Khách (GET /api/me xác nhận chưa có phiên) và người vừa bấm Đăng xuất được
// đưa tới trang đăng nhập kèm ?next= để quay lại đúng trang này sau khi đăng nhập. Công dân đang dùng trang mà gặp 401
// (hết hạn, thu hồi) thì KHÔNG chuyển trang: sessionExpired = true và SessionExpiredDialog (layout) cho đăng nhập lại
// tại chỗ. Bị khóa giữa chừng thì AccountLockedWatcher tự đăng xuất và đưa về trang đăng nhập kèm ?reason=locked: không
// chuyển trang ở đây, kẻo đè mất thông báo bị khóa, và cũng không mở hộp thoại.
// Với requirePasswordChanged, citizen là undefined trong lúc chuyển sang trang đổi mật khẩu: trang chỉ dựng nội dung (và
// gọi API) khi có citizen.
export function useRequireCitizen(
  path: string,
  { requirePasswordChanged = false, keepOnSessionExpired = false }: RequireCitizenOptions = {},
) {
  const router = useRouter();
  const current = useCurrentCitizen();
  const [lastCitizen, setLastCitizen] = useState<CurrentCitizen>();
  const [endedBy, setEndedBy] = useState<EndedBy | null>(null);
  // Ghi nhớ công dân cuối cùng ngay trong lúc render (mẫu "điều chỉnh state theo props"), để lần 401 kế tiếp đã có sẵn.
  if (current.citizen && current.citizen !== lastCitizen) setLastCitizen(current.citizen);

  const guest = !current.isLoading && !current.signedIn;
  const sessionExpired = lastCitizen !== undefined && !current.citizen && !current.isLoading && endedBy === null;
  const mustChangePassword = requirePasswordChanged && (current.citizen?.must_change_password ?? false);

  useEffect(
    () =>
      subscribeCitizenSession((event) => {
        if (event === "locked") setEndedBy("locked");
        else if (event === "signed-out" && isDeliberateSignOut()) setEndedBy("signed-out");
        else if (event === "signed-in") setEndedBy(null);
      }),
    [],
  );

  useEffect(() => {
    if (guest && !sessionExpired && endedBy !== "locked") {
      router.replace(`${CITIZEN_LOGIN}?next=${encodeURIComponent(path)}`);
    }
  }, [guest, sessionExpired, endedBy, path, router]);

  useEffect(() => {
    if (mustChangePassword) router.replace(CITIZEN_PASSWORD);
  }, [mustChangePassword, router]);

  const expiredCitizenId = sessionExpired ? (lastCitizen?.citizen_id_number ?? "") : null;
  useEffect(() => markSessionExpired(expiredCitizenId), [expiredCitizenId]);
  // Rời trang thì đóng hộp thoại (hộp thoại chỉ có nghĩa trên trang cần đăng nhập).
  useEffect(() => () => markSessionExpired(null), []);

  const citizen = mustChangePassword
    ? undefined
    : (current.citizen ?? (keepOnSessionExpired && sessionExpired ? lastCitizen : undefined));
  return { ...current, guest: guest && !sessionExpired, sessionExpired, citizen };
}
