"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef } from "react";

import { useCurrentCitizen } from "@/hooks/use-current-citizen";
import { CITIZEN_LOGIN } from "@/lib/citizen-paths";
import { subscribeCitizenSession } from "@/lib/citizen-session";

// useRequireCitizen cho trang cần đăng nhập: khách (GET /api/me xác nhận chưa có phiên, hoặc vừa đăng xuất) được đưa
// tới trang đăng nhập kèm ?next= để quay lại đúng trang này sau khi đăng nhập. Bị khóa giữa chừng thì AccountLockedWatcher
// tự đăng xuất và đưa về trang đăng nhập kèm ?reason=locked: không chuyển trang ở đây, kẻo đè mất thông báo bị khóa.
export function useRequireCitizen(path: string) {
  const router = useRouter();
  const current = useCurrentCitizen();
  const guest = !current.isLoading && !current.signedIn;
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

  return { ...current, guest };
}
