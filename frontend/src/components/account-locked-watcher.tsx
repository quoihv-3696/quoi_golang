"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect, useRef } from "react";

import { ADMIN_LOGIN } from "@/lib/admin-paths";
import { subscribeAdminLocked } from "@/lib/admin-session";
import { adminTokens, api } from "@/lib/api-client";
import { CITIZEN_LOGIN } from "@/lib/citizen-paths";
import { LOGOUT_INIT } from "@/lib/psms-client-header";
import { citizenApi, citizenTokens, subscribeCitizenSession, withDeliberateSignOut } from "@/lib/citizen-session";

const SETTLE_MS = 3000;

// Tài khoản đang đăng nhập bị khóa giữa chừng (API trả 403 account_locked ở bất kỳ lời gọi nào): đăng xuất rồi đưa về
// trang đăng nhập tương ứng kèm ?reason=locked để trang đó hiện thông báo. Mount một lần ở AppProviders.
// Cũng đưa tab quản trị về trang đăng nhập khi người dùng đăng xuất ở tab khác (BroadcastChannel của adminTokens).
export function AccountLockedWatcher() {
  const router = useRouter();
  const queryClient = useQueryClient();
  // Nhiều lời gọi cùng trả 403 một lúc chỉ đăng xuất một lần; sau khoảng này lần khóa kế tiếp (đăng nhập lại rồi bị khóa
  // tiếp) mới được xử lý lại.
  const busy = useRef({ admin: false, citizen: false });
  const settle = (key: "admin" | "citizen") => setTimeout(() => (busy.current[key] = false), SETTLE_MS);

  useEffect(
    () =>
      subscribeAdminLocked(async () => {
        if (busy.current.admin) return;
        // Đã ở trang đăng nhập (phiên cũ của tài khoản khóa): chỉ thu hồi phiên, không chuyển trang.
        if (window.location.pathname === ADMIN_LOGIN) {
          await api.POST("/admin/auth/logout", LOGOUT_INIT).catch(() => undefined);
          adminTokens.clear({ broadcast: true });
          return;
        }
        busy.current.admin = true;
        try {
          await api.POST("/admin/auth/logout", LOGOUT_INIT);
        } catch {
          // Kết quả đăng xuất không quan trọng: dù lỗi mạng vẫn phải đưa người dùng khỏi trang quản trị.
        }
        adminTokens.clear({ broadcast: true });
        // Chuyển trang trước rồi mới xóa cache: xóa khi khung trang còn hiển thị sẽ gọi lại /me.
        router.replace(`${ADMIN_LOGIN}?reason=locked`);
        queryClient.clear();
        settle("admin");
      }),
    [router, queryClient],
  );

  // Đăng xuất chủ động ở tab quản trị khác: tab này cũng về trang đăng nhập (đã ở đó thì thôi).
  useEffect(
    () =>
      adminTokens.subscribe((event) => {
        if (event !== "remote-signed-out" || window.location.pathname === ADMIN_LOGIN) return;
        router.replace(ADMIN_LOGIN);
        queryClient.clear();
      }),
    [router, queryClient],
  );

  useEffect(
    () =>
      subscribeCitizenSession(async (event) => {
        if (event !== "locked" || busy.current.citizen) return;
        // Đang ở trang đăng nhập (vd. mở lại với phiên của tài khoản đã khóa): đăng xuất để thu hồi phiên ngay, không chuyển trang.
        if (window.location.pathname === CITIZEN_LOGIN) {
          await citizenApi.POST("/auth/logout", LOGOUT_INIT).catch(() => undefined);
          citizenTokens.clear({ broadcast: true });
          return;
        }
        busy.current.citizen = true;
        try {
          await citizenApi.POST("/auth/logout", LOGOUT_INIT);
        } catch {
          // Như phía quản trị: lỗi đăng xuất không chặn việc về trạng thái khách.
        }
        // clear() phát "signed-out" qua citizenSession; bị khóa nên coi như đăng xuất chủ động ở mọi tab.
        withDeliberateSignOut(() => citizenTokens.clear({ broadcast: true }));
        router.replace(`${CITIZEN_LOGIN}?reason=locked`);
        settle("citizen");
      }),
    [router],
  );

  return null;
}
