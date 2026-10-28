"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense } from "react";
import { toast } from "sonner";

import { LoginForm, type LoginValues } from "@/components/login-form";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { CURRENT_ADMIN_QUERY_KEY } from "@/hooks/use-current-admin";
import { api, apiErrorMessage } from "@/lib/api-client";
import { ADMIN_CHANGE_PASSWORD, ADMIN_HOME } from "@/lib/admin-paths";
import { toCurrentAdmin } from "@/lib/current-admin";
import { safeNextPath } from "@/lib/safe-next-path";

export default function LoginPage() {
  return (
    <main className="bg-muted flex min-h-svh items-center justify-center p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>Dịch vụ công – Quản trị</CardTitle>
          <CardDescription>Đăng nhập bằng email cán bộ được cấp.</CardDescription>
        </CardHeader>
        <CardContent>
          {/* useSearchParams cần Suspense khi bật Cache Components */}
          <Suspense>
            <LoginWithApi />
          </Suspense>
        </CardContent>
      </Card>
    </main>
  );
}

// Cookie admin_token do API set (HttpOnly); trang chỉ điều hướng theo kết quả.
function LoginWithApi() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();

  async function submitLogin(values: LoginValues) {
    let result;
    try {
      result = await api.POST("/admin/auth/login", { body: values });
    } catch {
      toast.error("Không kết nối được máy chủ. Vui lòng thử lại.");
      return;
    }
    const { data, error } = result;
    if (!data) {
      // 401 sai email / mật khẩu, 403 bị khóa, 429 sai quá nhiều lần: API đã có thông báo tiếng Việt.
      toast.error(apiErrorMessage(error, "Đăng nhập không thành công, vui lòng thử lại."));
      return;
    }
    let admin;
    try {
      admin = toCurrentAdmin(data.staff);
    } catch {
      toast.error("Không đọc được thông tin tài khoản. Vui lòng tải lại trang.");
      return;
    }
    queryClient.setQueryData(CURRENT_ADMIN_QUERY_KEY, admin);
    const next = safeNextPath(searchParams.get("next"), window.location.origin, ADMIN_HOME);
    router.replace(admin.must_change_password ? ADMIN_CHANGE_PASSWORD : next);
  }

  return <LoginForm onSubmit={submitLogin} />;
}
