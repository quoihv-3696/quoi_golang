"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { ADMIN_LOGIN } from "@/lib/admin-paths";
import { adminTokens, api } from "@/lib/api-client";
import { LOGOUT_INIT } from "@/lib/psms-client-header";

// Đăng xuất qua API (chặn token, thu hồi refresh token, xóa cookie) rồi về /login. 401 nghĩa là phiên đã hết sẵn nên cũng coi như đã đăng xuất.
export function useLogout() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return async function logout() {
    let status: number;
    try {
      status = (await api.POST("/admin/auth/logout", LOGOUT_INIT)).response.status;
    } catch {
      toast.error("Không kết nối được máy chủ. Vui lòng thử lại.");
      return;
    }
    if (status !== 204 && status !== 401) {
      toast.error("Chưa đăng xuất được, vui lòng thử lại.");
      return;
    }
    // Xóa access token và báo các tab khác về trang đăng nhập.
    adminTokens.clear({ broadcast: true });
    // Chuyển trang trước rồi mới xóa cache: xóa khi khung trang còn hiển thị sẽ gọi lại /me và nhảy sang /login?next=.
    router.replace(ADMIN_LOGIN);
    queryClient.clear();
  };
}
