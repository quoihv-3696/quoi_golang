"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef } from "react";

import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { CITIZEN_LOGIN, CITIZEN_PASSWORD } from "@/lib/citizen-paths";
import { subscribeCitizenSession } from "@/lib/citizen-session";

type RequireCitizenOptions = {
  // Trang gọi API chỉ dành cho tài khoản đã đổi mật khẩu (API trả 403 password_change_required): tài khoản còn cờ
  // must_change_password được chuyển sang trang đổi mật khẩu.
  requirePasswordChanged?: boolean;
};

// useRequireCitizen cho trang cần đăng nhập: khách (GET /api/me xác nhận chưa có phiên, hoặc vừa đăng xuất) được đưa
// tới trang đăng nhập kèm ?next= để quay lại đúng trang này sau khi đăng nhập. Bị khóa giữa chừng thì AccountLockedWatcher
// tự đăng xuất và đưa về trang đăng nhập kèm ?reason=locked: không chuyển trang ở đây, kẻo đè mất thông báo bị khóa.
// Với requirePasswordChanged, citizen là undefined trong lúc chuyển sang trang đổi mật khẩu: trang chỉ dựng nội dung (và
// gọi API) khi có citizen.
export function useRequireCitizen(path: string, { requirePasswordChanged = false }: RequireCitizenOptions = {}) {
  const router = useRouter();
  const current = useCurrentCitizen();
  const guest = !current.isLoading && !current.signedIn;
  const mustChangePassword = requirePasswordChanged && (current.citizen?.must_change_password ?? false);
  const locked = useRef(false);

  useEffect(
    () =>
      subscribeCitizenSession((event) => {
        if (event === "locked") locked.current = true;
      }),
    [],
  );

  useEffect(() => {
    if (guest && !locked.current) router.replace(`${CITIZEN_LOGIN}?next=${encodeURIComponent(path)}`);
  }, [guest, path, router]);

  useEffect(() => {
    if (mustChangePassword) router.replace(CITIZEN_PASSWORD);
  }, [mustChangePassword, router]);

  return { ...current, guest, citizen: mustChangePassword ? undefined : current.citizen };
}
