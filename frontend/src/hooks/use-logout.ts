"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { ADMIN_LOGIN } from "@/lib/admin-paths";
import { api } from "@/lib/api-client";

// Đăng xuất qua API (chặn token, xóa cookie) rồi về /login. 401 nghĩa là phiên đã hết sẵn nên cũng coi như đã đăng xuất.
export function useLogout() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return async function logout() {
    let status: number;
    try {
      status = (await api.POST("/admin/auth/logout")).response.status;
    } catch {
      toast.error("Không kết nối được máy chủ. Vui lòng thử lại.");
      return;
    }
    if (status !== 204 && status !== 401) {
      toast.error("Chưa đăng xuất được, vui lòng thử lại.");
      return;
    }
    // Chuyển trang trước rồi mới xóa cache: xóa khi khung trang còn hiển thị sẽ gọi lại /me và nhảy sang /login?next=.
    router.replace(ADMIN_LOGIN);
    queryClient.clear();
  };
}
